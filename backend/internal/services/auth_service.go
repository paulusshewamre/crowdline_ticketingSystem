package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

// DefaultRefreshTokenTTL is used when NewAuthService receives a non-positive TTL,
// matching the Phase 1 v4.0 default of 7 days (REFRESH_TOKEN_TTL_DAYS=7).
const DefaultRefreshTokenTTL = 7 * 24 * time.Hour

// Precomputed valid bcrypt cost-12 hash used on unknown-email login attempts
// so response timing matches wrong-password checks (anti-enumeration).
const dummyPasswordHash = "$2a$12$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW"

// AuthService implements FR-01 registration, authentication, token rotation,
// reuse detection, logout revocation, and self-service profile updates.
type AuthService struct {
	txManager       repositories.TransactionManager
	userRepo        repositories.UserRepository
	tokenRepo       repositories.RefreshTokenRepository
	auditRepo       repositories.AuditLogRepository
	jwtManager      *utils.JWTManager
	refreshTokenTTL time.Duration
	now             func() time.Time
	verifyPassword  func(password, encodedHash string) bool
}

// NewAuthService constructs an AuthService after validating its required dependencies.
func NewAuthService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo repositories.AuditLogRepository,
	jwtManager *utils.JWTManager,
	refreshTokenTTL time.Duration,
) (*AuthService, error) {
	if txManager == nil {
		return nil, fmt.Errorf("txManager cannot be nil")
	}
	if userRepo == nil {
		return nil, fmt.Errorf("userRepo cannot be nil")
	}
	if tokenRepo == nil {
		return nil, fmt.Errorf("tokenRepo cannot be nil")
	}
	if auditRepo == nil {
		return nil, fmt.Errorf("auditRepo cannot be nil")
	}
	if jwtManager == nil {
		return nil, fmt.Errorf("jwtManager cannot be nil")
	}
	if refreshTokenTTL <= 0 {
		refreshTokenTTL = DefaultRefreshTokenTTL
	}

	return &AuthService{
		txManager:       txManager,
		userRepo:        userRepo,
		tokenRepo:       tokenRepo,
		auditRepo:       auditRepo,
		jwtManager:      jwtManager,
		refreshTokenTTL: refreshTokenTTL,
		now:             time.Now,
		verifyPassword:  utils.VerifyPassword,
	}, nil
}

// Register creates a new CUSTOMER or ORGANIZER user account (never ADMIN).
func (s *AuthService) Register(ctx context.Context, req dto.RegisterRequest, ipAddress string) (dto.UserResponse, error) {
	fullName := strings.TrimSpace(req.FullName)
	fullNameLen := utf8.RuneCountInString(fullName)
	if fullNameLen < 2 || fullNameLen > 150 {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_FULL_NAME",
			"Full name must be between 2 and 150 characters",
			map[string]string{"field": "full_name"},
		)
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !isValidEmail(email) {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EMAIL",
			"A valid email address is required",
			map[string]string{"field": "email"},
		)
	}

	if !req.Role.IsValid() {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ROLE",
			"Role must be CUSTOMER or ORGANIZER",
			map[string]string{"field": "role"},
		)
	}
	if !req.Role.IsSelfRegistrable() {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrForbidden,
			"SELF_REGISTRATION_FORBIDDEN",
			"Administrator accounts cannot be self-registered",
			map[string]string{"field": "role"},
		)
	}

	var phone *string
	if req.Phone != nil {
		trimmed := strings.TrimSpace(*req.Phone)
		if utf8.RuneCountInString(trimmed) > 30 {
			return dto.UserResponse{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_PHONE",
				"Phone number must not exceed 30 characters",
				map[string]string{"field": "phone"},
			)
		}
		if trimmed != "" {
			phone = &trimmed
		}
	}

	passwordHash, err := utils.HashPassword(req.Password)
	if err != nil {
		return dto.UserResponse{}, err
	}

	user := &models.User{
		FullName:     fullName,
		Email:        email,
		PasswordHash: passwordHash,
		Phone:        phone,
		Role:         req.Role,
		IsActive:     true,
		TokenVersion: 1,
	}

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := s.userRepo.Create(txCtx, user); err != nil {
			return err
		}

		details, err := json.Marshal(map[string]string{"role": string(user.Role)})
		if err != nil {
			return err
		}
		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &user.ID,
			Action:     "USER_REGISTERED",
			EntityType: "user",
			EntityID:   &user.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if err != nil {
		return dto.UserResponse{}, err
	}

	return dto.ToUserResponse(user), nil
}

// Login authenticates email + password and issues a short-lived JWT plus a new refresh token family.
func (s *AuthService) Login(ctx context.Context, req dto.LoginRequest, ipAddress string) (dto.AuthSessionResult, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !isValidEmail(email) {
		return dto.AuthSessionResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EMAIL",
			"A valid email address is required",
			map[string]string{"field": "email"},
		)
	}

	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			_ = s.verifyPassword(req.Password, dummyPasswordHash)
			return dto.AuthSessionResult{}, invalidCredentialsError()
		}
		return dto.AuthSessionResult{}, err
	}

	if !s.verifyPassword(req.Password, user.PasswordHash) {
		return dto.AuthSessionResult{}, invalidCredentialsError()
	}

	if !user.IsActive {
		return dto.AuthSessionResult{}, accountDeactivatedError()
	}

	rawRefresh, refreshHash, err := utils.GenerateRefreshToken()
	if err != nil {
		return dto.AuthSessionResult{}, err
	}

	var result dto.AuthSessionResult
	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		lockedUser, err := s.userRepo.GetByIDForUpdate(txCtx, user.ID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return invalidCredentialsError()
			}
			return err
		}
		if lockedUser.PasswordHash != user.PasswordHash {
			return invalidCredentialsError()
		}
		if !lockedUser.IsActive {
			return accountDeactivatedError()
		}

		accessToken, err := s.jwtManager.GenerateAccessToken(lockedUser.ID, lockedUser.Role, lockedUser.TokenVersion)
		if err != nil {
			return err
		}

		now := s.now().UTC()
		familyID := uuid.New()
		refreshRecord := &models.RefreshToken{
			UserID:    lockedUser.ID,
			FamilyID:  familyID,
			TokenHash: refreshHash,
			ExpiresAt: now.Add(s.refreshTokenTTL),
		}
		if err := s.tokenRepo.Create(txCtx, refreshRecord); err != nil {
			return err
		}

		details, err := json.Marshal(map[string]string{"family_id": familyID.String()})
		if err != nil {
			return err
		}
		if err := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &lockedUser.ID,
			Action:     "USER_LOGGED_IN",
			EntityType: "user",
			EntityID:   &lockedUser.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); err != nil {
			return err
		}

		result = dto.AuthSessionResult{
			Response: dto.LoginResponse{
				AccessToken: accessToken,
				User:        dto.ToUserResponse(lockedUser),
			},
			RawRefreshToken: rawRefresh,
		}
		return nil
	})
	if err != nil {
		return dto.AuthSessionResult{}, err
	}

	return result, nil
}

// Refresh rotates a valid refresh token within its family_id, or revokes the entire
// family_id and commits an audit record if reuse of an already-rotated token is detected.
func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string, ipAddress string) (dto.RefreshSessionResult, error) {
	tokenHash := utils.HashRefreshToken(rawRefreshToken)
	if tokenHash == "" {
		return dto.RefreshSessionResult{}, domain.NewError(
			domain.ErrUnauthorized,
			"INVALID_REFRESH_TOKEN",
			"Refresh token is missing or invalid",
			nil,
		)
	}

	var (
		result  dto.RefreshSessionResult
		authErr error
	)

	txErr := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		tokenHint, err := s.tokenRepo.GetByHash(txCtx, tokenHash)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				authErr = domain.NewError(
					domain.ErrUnauthorized,
					"INVALID_REFRESH_TOKEN",
					"Refresh token is invalid",
					nil,
				)
				return nil
			}
			return err
		}

		user, err := s.userRepo.GetByIDForUpdate(txCtx, tokenHint.UserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				authErr = domain.ErrUnauthorized
				return nil
			}
			return err
		}

		existing, err := s.tokenRepo.GetByHashForUpdate(txCtx, tokenHash)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				authErr = domain.NewError(
					domain.ErrUnauthorized,
					"INVALID_REFRESH_TOKEN",
					"Refresh token is invalid",
					nil,
				)
				return nil
			}
			return err
		}

		isReused := existing.UsedAt != nil ||
			(existing.RevokeReason != nil && *existing.RevokeReason == models.RevokeReasonRotated)
		if isReused {
			if err := s.tokenRepo.RevokeFamily(txCtx, existing.FamilyID, models.RevokeReasonReuseDetected, now); err != nil {
				return err
			}
			details, err := json.Marshal(map[string]string{
				"family_id":      existing.FamilyID.String(),
				"replayed_token": existing.ID.String(),
			})
			if err != nil {
				return err
			}
			if err := s.auditRepo.Create(txCtx, &models.AuditLog{
				UserID:     &existing.UserID,
				Action:     "REFRESH_TOKEN_REUSE_DETECTED",
				EntityType: "refresh_token",
				EntityID:   &existing.ID,
				Details:    details,
				IPAddress:  normalizeIP(ipAddress),
			}); err != nil {
				return err
			}
			authErr = domain.NewError(
				domain.ErrUnauthorized,
				"REFRESH_TOKEN_REUSE_DETECTED",
				"Refresh token reuse detected; session revoked",
				nil,
			)
			return nil
		}

		if existing.RevokedAt != nil || !existing.ExpiresAt.After(now) {
			authErr = domain.NewError(
				domain.ErrUnauthorized,
				"REFRESH_TOKEN_EXPIRED_OR_REVOKED",
				"Refresh token has expired or been revoked",
				nil,
			)
			return nil
		}

		if !user.IsActive {
			if err := s.tokenRepo.RevokeFamily(txCtx, existing.FamilyID, models.RevokeReasonUserDeactivated, now); err != nil {
				return err
			}
			authErr = accountDeactivatedError()
			return nil
		}

		if err := s.tokenRepo.MarkRotated(txCtx, existing.ID, now); err != nil {
			return err
		}

		newRaw, newHash, err := utils.GenerateRefreshToken()
		if err != nil {
			return err
		}

		parentID := existing.ID
		childToken := &models.RefreshToken{
			UserID:        user.ID,
			FamilyID:      existing.FamilyID,
			ParentTokenID: &parentID,
			TokenHash:     newHash,
			ExpiresAt:     now.Add(s.refreshTokenTTL),
		}
		if err := s.tokenRepo.Create(txCtx, childToken); err != nil {
			return err
		}

		accessToken, err := s.jwtManager.GenerateAccessToken(user.ID, user.Role, user.TokenVersion)
		if err != nil {
			return err
		}

		result = dto.RefreshSessionResult{
			Response: dto.RefreshResponse{
				AccessToken: accessToken,
			},
			RawRefreshToken: newRaw,
		}
		return nil
	})
	if txErr != nil {
		return dto.RefreshSessionResult{}, txErr
	}
	if authErr != nil {
		return dto.RefreshSessionResult{}, authErr
	}

	return result, nil
}

// Logout revokes the single session family associated with the refresh token (if present)
// and records an audit event.
func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string, actorUserID *uuid.UUID, ipAddress string) error {
	tokenHash := utils.HashRefreshToken(rawRefreshToken)
	hasActor := actorUserID != nil && *actorUserID != uuid.Nil
	if tokenHash == "" && !hasActor {
		return domain.ErrUnauthorized
	}

	return s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()
		var resolvedUserID *uuid.UUID
		if hasActor {
			uid := *actorUserID
			resolvedUserID = &uid
		}
		var familyID *uuid.UUID

		if tokenHash != "" {
			existing, err := s.tokenRepo.GetByHashForUpdate(txCtx, tokenHash)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if existing != nil {
				if hasActor && existing.UserID != *actorUserID {
					return domain.NewError(
						domain.ErrForbidden,
						"REFRESH_TOKEN_FORBIDDEN",
						"Refresh token does not belong to the authenticated user",
						nil,
					)
				}
				if err := s.tokenRepo.RevokeFamily(txCtx, existing.FamilyID, models.RevokeReasonLogout, now); err != nil {
					return err
				}
				fid := existing.FamilyID
				familyID = &fid
				if resolvedUserID == nil {
					uid := existing.UserID
					resolvedUserID = &uid
				}
			}
		}

		if resolvedUserID == nil || *resolvedUserID == uuid.Nil {
			return domain.ErrUnauthorized
		}

		var details []byte
		if familyID != nil {
			var err error
			details, err = json.Marshal(map[string]string{"family_id": familyID.String()})
			if err != nil {
				return err
			}
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     resolvedUserID,
			Action:     "USER_LOGGED_OUT",
			EntityType: "user",
			EntityID:   resolvedUserID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
}

// GetMe returns the current profile of an active authenticated user.
func (s *AuthService) GetMe(ctx context.Context, userID uuid.UUID) (dto.UserResponse, error) {
	if userID == uuid.Nil {
		return dto.UserResponse{}, domain.ErrUnauthorized
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return dto.UserResponse{}, domain.ErrUnauthorized
		}
		return dto.UserResponse{}, err
	}
	if !user.IsActive {
		return dto.UserResponse{}, accountDeactivatedError()
	}

	return dto.ToUserResponse(user), nil
}

// UpdateMe updates full_name/phone and/or changes the user's password.
func (s *AuthService) UpdateMe(ctx context.Context, userID uuid.UUID, req dto.UpdateMeRequest, ipAddress string) (dto.UserResponse, error) {
	if userID == uuid.Nil {
		return dto.UserResponse{}, domain.ErrUnauthorized
	}

	if req.CurrentPassword != nil && req.NewPassword == nil {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrValidation,
			"NEW_PASSWORD_REQUIRED",
			"New password is required when current_password is provided",
			map[string]string{"field": "new_password"},
		)
	}

	if req.NewPassword != nil {
		if req.CurrentPassword == nil || *req.CurrentPassword == "" {
			return dto.UserResponse{}, domain.NewError(
				domain.ErrValidation,
				"CURRENT_PASSWORD_REQUIRED",
				"Current password is required to set a new password",
				map[string]string{"field": "current_password"},
			)
		}
		if err := utils.ValidatePasswordLength(*req.NewPassword); err != nil {
			return dto.UserResponse{}, err
		}
	}

	if req.FullName == nil && req.Phone == nil && req.NewPassword == nil {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrValidation,
			"EMPTY_UPDATE",
			"At least one field (full_name, phone, or new_password) must be provided",
			nil,
		)
	}

	var updatedUser *models.User

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		user, err := s.userRepo.GetByIDForUpdate(txCtx, userID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.ErrUnauthorized
			}
			return err
		}
		if !user.IsActive {
			return accountDeactivatedError()
		}

		if req.NewPassword != nil && !s.verifyPassword(*req.CurrentPassword, user.PasswordHash) {
			return domain.NewError(
				domain.ErrUnauthorized,
				"INVALID_CURRENT_PASSWORD",
				"Current password is incorrect",
				map[string]string{"field": "current_password"},
			)
		}

		if req.FullName != nil || req.Phone != nil {
			fullName := user.FullName
			if req.FullName != nil {
				trimmed := strings.TrimSpace(*req.FullName)
				trimmedLen := utf8.RuneCountInString(trimmed)
				if trimmedLen < 2 || trimmedLen > 150 {
					return domain.NewError(
						domain.ErrValidation,
						"INVALID_FULL_NAME",
						"Full name must be between 2 and 150 characters",
						map[string]string{"field": "full_name"},
					)
				}
				fullName = trimmed
			}

			phone := user.Phone
			if req.Phone != nil {
				trimmedPhone := strings.TrimSpace(*req.Phone)
				if utf8.RuneCountInString(trimmedPhone) > 30 {
					return domain.NewError(
						domain.ErrValidation,
						"INVALID_PHONE",
						"Phone number must not exceed 30 characters",
						map[string]string{"field": "phone"},
					)
				}
				if trimmedPhone == "" {
					phone = nil
				} else {
					phone = &trimmedPhone
				}
			}

			user, err = s.userRepo.UpdateProfile(txCtx, userID, fullName, phone)
			if err != nil {
				return err
			}
		}

		if req.NewPassword != nil {
			newHash, err := utils.HashPassword(*req.NewPassword)
			if err != nil {
				return err
			}

			user, err = s.userRepo.UpdatePasswordAndBumpTokenVersion(txCtx, userID, newHash)
			if err != nil {
				return err
			}

			now := s.now().UTC()
			if err := s.tokenRepo.RevokeAllByUserID(txCtx, userID, models.RevokeReasonPasswordChanged, now); err != nil {
				return err
			}

			if err := s.auditRepo.Create(txCtx, &models.AuditLog{
				UserID:     &userID,
				Action:     "USER_PASSWORD_CHANGED",
				EntityType: "user",
				EntityID:   &userID,
				IPAddress:  normalizeIP(ipAddress),
			}); err != nil {
				return err
			}
		} else {
			if err := s.auditRepo.Create(txCtx, &models.AuditLog{
				UserID:     &userID,
				Action:     "USER_PROFILE_UPDATED",
				EntityType: "user",
				EntityID:   &userID,
				IPAddress:  normalizeIP(ipAddress),
			}); err != nil {
				return err
			}
		}

		updatedUser = user
		return nil
	})
	if err != nil {
		return dto.UserResponse{}, err
	}

	return dto.ToUserResponse(updatedUser), nil
}

func invalidCredentialsError() error {
	return domain.NewError(
		domain.ErrUnauthorized,
		"INVALID_CREDENTIALS",
		"Invalid email or password",
		nil,
	)
}

func accountDeactivatedError() error {
	return domain.NewError(
		domain.ErrForbidden,
		"ACCOUNT_DEACTIVATED",
		"Your account has been deactivated",
		nil,
	)
}

func isValidEmail(email string) bool {
	if email == "" || len(email) > 255 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || at >= len(email)-1 {
		return false
	}
	domainPart := email[at+1:]
	return strings.Contains(domainPart, ".") &&
		!strings.HasPrefix(domainPart, ".") &&
		!strings.HasSuffix(domainPart, ".") &&
		!strings.Contains(domainPart, "..")
}

func normalizeIP(ip string) *string {
	trimmed := strings.TrimSpace(ip)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

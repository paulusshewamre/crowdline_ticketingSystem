package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

const (
	defaultUsersPage  = 1
	defaultUsersLimit = 20
	maxUsersLimit     = 100
)

// UserService implements FR-02 administrative user listing, filtering,
// and immediate account activation/deactivation.
type UserService struct {
	txManager repositories.TransactionManager
	userRepo  repositories.UserRepository
	tokenRepo repositories.RefreshTokenRepository
	auditRepo repositories.AuditLogRepository
	now       func() time.Time
}

// NewUserService constructs a UserService after validating its required dependencies.
func NewUserService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo repositories.AuditLogRepository,
) (*UserService, error) {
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

	return &UserService{
		txManager: txManager,
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		auditRepo: auditRepo,
		now:       time.Now,
	}, nil
}

// ListUsers returns a paginated, filterable list of user accounts for administrators (§15.1).
func (s *UserService) ListUsers(ctx context.Context, query dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error) {
	page := query.Page
	if page == 0 {
		page = defaultUsersPage
	} else if page < 0 {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGE",
			"Page must be greater than or equal to 1",
			map[string]string{"field": "page"},
		)
	}

	limit := query.Limit
	if limit == 0 {
		limit = defaultUsersLimit
	} else if limit < 0 || limit > maxUsersLimit {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_LIMIT",
			fmt.Sprintf("Limit must be between 1 and %d", maxUsersLimit),
			map[string]string{"field": "limit"},
		)
	}

	var rolePtr *models.UserRole
	if rawRole := strings.ToUpper(strings.TrimSpace(query.Role)); rawRole != "" {
		role := models.UserRole(rawRole)
		if !role.IsValid() {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_ROLE_FILTER",
				"Role filter must be ADMIN, ORGANIZER, or CUSTOMER",
				map[string]string{"field": "role"},
			)
		}
		rolePtr = &role
	}

	var activePtr *bool
	if rawActive := strings.ToLower(strings.TrimSpace(query.IsActive)); rawActive != "" {
		switch rawActive {
		case "true":
			val := true
			activePtr = &val
		case "false":
			val := false
			activePtr = &val
		default:
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_ACTIVE_FILTER",
				"is_active filter must be 'true' or 'false'",
				map[string]string{"field": "is_active"},
			)
		}
	}

	users, total, err := s.userRepo.List(ctx, repositories.UserListFilter{
		Role:     rolePtr,
		IsActive: activePtr,
		Query:    strings.TrimSpace(query.Query),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	items := make([]dto.UserResponse, 0, len(users))
	for i := range users {
		items = append(items, dto.ToUserResponse(&users[i]))
	}

	var totalPages int64
	if total > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}

	return items, dto.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// UpdateUserStatus activates or deactivates a user account. When deactivating (isActive == false),
// it atomically increments token_version, revokes all active refresh tokens, and records an audit log.
func (s *UserService) UpdateUserStatus(
	ctx context.Context,
	actorAdminID uuid.UUID,
	targetUserID uuid.UUID,
	isActive bool,
	ipAddress string,
) (dto.UserResponse, error) {
	if actorAdminID == uuid.Nil {
		return dto.UserResponse{}, domain.ErrUnauthorized
	}
	if targetUserID == uuid.Nil {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_USER_ID",
			"Target user ID is invalid",
			map[string]string{"field": "id"},
		)
	}
	if actorAdminID == targetUserID && !isActive {
		return dto.UserResponse{}, domain.NewError(
			domain.ErrForbidden,
			"SELF_DEACTIVATION_FORBIDDEN",
			"Administrators cannot deactivate their own account",
			nil,
		)
	}

	var updatedUser *models.User

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		existing, err := s.userRepo.GetByIDForUpdate(txCtx, targetUserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(
					domain.ErrNotFound,
					"USER_NOT_FOUND",
					"The requested user was not found",
					nil,
				)
			}
			return err
		}

		previousActive := existing.IsActive
		shouldDeactivate := !isActive

		updated, err := s.userRepo.UpdateStatus(txCtx, targetUserID, isActive, shouldDeactivate)
		if err != nil {
			return err
		}

		now := s.now().UTC()
		if shouldDeactivate {
			if err := s.tokenRepo.RevokeAllByUserID(txCtx, targetUserID, models.RevokeReasonUserDeactivated, now); err != nil {
				return err
			}
		}

		action := "USER_REACTIVATED"
		if shouldDeactivate {
			action = "USER_DEACTIVATED"
		}

		details, err := json.Marshal(map[string]any{
			"target_user_id":     targetUserID.String(),
			"previous_is_active": previousActive,
			"is_active":          updated.IsActive,
			"token_version":      updated.TokenVersion,
		})
		if err != nil {
			return err
		}

		if err := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &actorAdminID,
			Action:     action,
			EntityType: "user",
			EntityID:   &targetUserID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); err != nil {
			return err
		}

		updatedUser = updated
		return nil
	})
	if err != nil {
		return dto.UserResponse{}, err
	}

	return dto.ToUserResponse(updatedUser), nil
}

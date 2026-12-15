package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/services"
	"crowdline/backend/internal/utils"
)

const (
	RefreshCookieName = "refresh_token"
	RefreshCookiePath = "/api/v1/auth"
)

// AuthService defines the authentication operations required by AuthHandler.
// *services.AuthService satisfies this interface implicitly.
type AuthService interface {
	Register(ctx context.Context, req dto.RegisterRequest, ipAddress string) (dto.UserResponse, error)
	Login(ctx context.Context, req dto.LoginRequest, ipAddress string) (dto.AuthSessionResult, error)
	Refresh(ctx context.Context, rawRefreshToken string, ipAddress string) (dto.RefreshSessionResult, error)
	Logout(ctx context.Context, rawRefreshToken string, actorUserID *uuid.UUID, ipAddress string) error
	GetMe(ctx context.Context, userID uuid.UUID) (dto.UserResponse, error)
	UpdateMe(ctx context.Context, userID uuid.UUID, req dto.UpdateMeRequest, ipAddress string) (dto.UserResponse, error)
}

// AuthHandler exposes HTTP endpoints for registration, login, token refresh, logout, and /auth/me.
type AuthHandler struct {
	authService     AuthService
	cookieSecure    bool
	refreshTokenTTL time.Duration
	allowedOrigins  map[string]struct{}
}

// NewAuthHandler constructs an AuthHandler with cookie and CSRF origin settings.
func NewAuthHandler(
	authService AuthService,
	cookieSecure bool,
	refreshTokenTTL time.Duration,
	allowedOrigins []string,
) *AuthHandler {
	if refreshTokenTTL <= 0 {
		refreshTokenTTL = services.DefaultRefreshTokenTTL
	}
	allowMap := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if norm, ok := utils.NormalizeOrigin(origin); ok {
			allowMap[norm] = struct{}{}
		}
	}
	return &AuthHandler{
		authService:     authService,
		cookieSecure:    cookieSecure,
		refreshTokenTTL: refreshTokenTTL,
		allowedOrigins:  allowMap,
	}
}

// Register godoc
// @Summary Register a new customer or organizer account
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body dto.RegisterRequest true "Registration payload"
// @Success 201 {object} dto.SuccessResponse{data=dto.UserResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Router /api/v1/auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if !bindJSON(c, &req) {
		return
	}

	user, err := h.authService.Register(c.Request.Context(), req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, user)
}

// Login godoc
// @Summary Authenticate with email and password
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body dto.LoginRequest true "Login credentials"
// @Success 200 {object} dto.SuccessResponse{data=dto.LoginResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Router /api/v1/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if !bindJSON(c, &req) {
		return
	}

	session, err := h.authService.Login(c.Request.Context(), req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	h.setRefreshCookie(c, session.RawRefreshToken)
	RespondSuccess(c, http.StatusOK, session.Response)
}

// Refresh godoc
// @Summary Rotate HttpOnly refresh token cookie and issue a new access JWT
// @Tags Auth
// @Produce json
// @Success 200 {object} dto.SuccessResponse{data=dto.RefreshResponse}
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Router /api/v1/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	if !h.validateCookieMutationOrigin(c) {
		return
	}

	rawCookie, err := c.Cookie(RefreshCookieName)
	if err != nil || strings.TrimSpace(rawCookie) == "" {
		h.clearRefreshCookie(c)
		RespondError(c, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Refresh token cookie is missing", nil)
		return
	}

	rotated, err := h.authService.Refresh(c.Request.Context(), rawCookie, c.ClientIP())
	if err != nil {
		if shouldClearRefreshCookie(err) {
			h.clearRefreshCookie(c)
		}
		RespondDomainError(c, err)
		return
	}

	h.setRefreshCookie(c, rotated.RawRefreshToken)
	RespondSuccess(c, http.StatusOK, rotated.Response)
}

// Logout godoc
// @Summary Revoke the current session refresh token family and clear the auth cookie
// @Tags Auth
// @Success 204 "No Content"
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Router /api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	if !h.validateCookieMutationOrigin(c) {
		return
	}

	rawCookie, _ := c.Cookie(RefreshCookieName)

	var actorUserID *uuid.UUID
	if uid, ok := middleware.GetAuthUserID(c); ok {
		actorUserID = &uid
	}

	err := h.authService.Logout(c.Request.Context(), rawCookie, actorUserID, c.ClientIP())
	h.clearRefreshCookie(c)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// GetMe godoc
// @Summary Retrieve the authenticated user's profile
// @Tags Auth
// @Security BearerAuth
// @Produce json
// @Success 200 {object} dto.SuccessResponse{data=dto.UserResponse}
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/auth/me [get]
func (h *AuthHandler) GetMe(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	user, err := h.authService.GetMe(c.Request.Context(), userID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, user)
}

// UpdateMe godoc
// @Summary Update the authenticated user's profile or change password
// @Tags Auth
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.UpdateMeRequest true "Profile or password update payload"
// @Success 200 {object} dto.SuccessResponse{data=dto.UserResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/auth/me [patch]
func (h *AuthHandler) UpdateMe(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.UpdateMeRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.authService.UpdateMe(c.Request.Context(), userID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

func (h *AuthHandler) setRefreshCookie(c *gin.Context, rawToken string) {
	maxAge := int(h.refreshTokenTTL.Seconds())
	if maxAge < 1 {
		maxAge = int(services.DefaultRefreshTokenTTL.Seconds())
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		RefreshCookieName,
		rawToken,
		maxAge,
		RefreshCookiePath,
		"",
		h.cookieSecure,
		true,
	)
}

func (h *AuthHandler) clearRefreshCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		RefreshCookieName,
		"",
		-1,
		RefreshCookiePath,
		"",
		h.cookieSecure,
		true,
	)
}

// shouldClearRefreshCookie clears the cookie only when the service error proves
// the refresh session is invalid, expired, revoked, reused, or belongs to a
// deactivated user. Transient DB/infrastructure errors preserve the cookie.
func shouldClearRefreshCookie(err error) bool {
	var domErr *domain.Error
	if errors.As(err, &domErr) {
		switch domErr.Code {
		case "INVALID_REFRESH_TOKEN",
			"REFRESH_TOKEN_EXPIRED_OR_REVOKED",
			"REFRESH_TOKEN_REUSE_DETECTED",
			"ACCOUNT_DEACTIVATED":
			return true
		default:
			return errors.Is(domErr.Sentinel, domain.ErrUnauthorized)
		}
	}
	return errors.Is(err, domain.ErrUnauthorized)
}

func (h *AuthHandler) validateCookieMutationOrigin(c *gin.Context) bool {
	if rawOrigin := strings.TrimSpace(c.GetHeader("Origin")); rawOrigin != "" {
		norm, ok := utils.NormalizeOrigin(rawOrigin)
		if !ok {
			RespondError(c, http.StatusForbidden, "CSRF_ORIGIN_FORBIDDEN", "Origin is invalid for cookie-authenticated requests", nil)
			return false
		}
		if _, allowed := h.allowedOrigins[norm]; !allowed {
			RespondError(c, http.StatusForbidden, "CSRF_ORIGIN_FORBIDDEN", "Origin is not permitted for cookie-authenticated requests", nil)
			return false
		}
		return true
	}

	if rawReferer := strings.TrimSpace(c.GetHeader("Referer")); rawReferer != "" {
		norm, ok := utils.ExtractOriginFromReferer(rawReferer)
		if !ok {
			RespondError(c, http.StatusForbidden, "CSRF_ORIGIN_FORBIDDEN", "Referer origin is invalid", nil)
			return false
		}
		if _, allowed := h.allowedOrigins[norm]; !allowed {
			RespondError(c, http.StatusForbidden, "CSRF_ORIGIN_FORBIDDEN", "Referer origin is not permitted for cookie-authenticated requests", nil)
			return false
		}
		return true
	}

	RespondError(c, http.StatusForbidden, "CSRF_ORIGIN_FORBIDDEN", "Origin or Referer header is required for cookie-authenticated requests", nil)
	return false
}

func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			RespondDomainError(c, err)
			return false
		}
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid or malformed request payload", nil)
		return false
	}
	return true
}

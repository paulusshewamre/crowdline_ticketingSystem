package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

const (
	ContextKeyUserID       = "auth_user_id"
	ContextKeyUserRole     = "auth_user_role"
	ContextKeyTokenVersion = "auth_token_version"
)

// JWTAuth validates the Bearer HS256 JWT and verifies live user status and token_version
// via a primary-key lookup so deactivated accounts and changed passwords invalidate immediately.
func JWTAuth(jwtManager *utils.JWTManager, userRepo repositories.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, ok := extractBearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortWithAuthError(c, http.StatusUnauthorized, "MISSING_OR_INVALID_TOKEN", "Authentication required")
			return
		}

		claims, err := jwtManager.ParseAccessToken(rawToken)
		if err != nil {
			abortWithAuthError(c, http.StatusUnauthorized, "INVALID_OR_EXPIRED_TOKEN", "Access token is invalid or expired")
			return
		}

		user, err := userRepo.GetByID(c.Request.Context(), claims.UserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				abortWithAuthError(c, http.StatusUnauthorized, "INVALID_OR_EXPIRED_TOKEN", "Access token is invalid or expired")
				return
			}
			abortWithAuthError(c, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "An unexpected internal error occurred")
			return
		}

		if user.TokenVersion != claims.TokenVersion {
			abortWithAuthError(c, http.StatusUnauthorized, "TOKEN_REVOKED", "Access token has been revoked")
			return
		}

		if !user.IsActive {
			abortWithAuthError(c, http.StatusForbidden, "ACCOUNT_DEACTIVATED", "Your account has been deactivated")
			return
		}

		c.Set(ContextKeyUserID, user.ID)
		c.Set(ContextKeyUserRole, user.Role)
		c.Set(ContextKeyTokenVersion, user.TokenVersion)
		c.Next()
	}
}

// OptionalJWTAuth populates auth context if a valid active Bearer token is supplied,
// without blocking requests whose Bearer token is missing or expired (e.g. POST /auth/logout).
func OptionalJWTAuth(jwtManager *utils.JWTManager, userRepo repositories.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, ok := extractBearerToken(c.GetHeader("Authorization"))
		if !ok {
			c.Next()
			return
		}

		claims, err := jwtManager.ParseAccessToken(rawToken)
		if err != nil {
			c.Next()
			return
		}

		user, err := userRepo.GetByID(c.Request.Context(), claims.UserID)
		if err != nil || !user.IsActive || user.TokenVersion != claims.TokenVersion {
			c.Next()
			return
		}

		c.Set(ContextKeyUserID, user.ID)
		c.Set(ContextKeyUserRole, user.Role)
		c.Set(ContextKeyTokenVersion, user.TokenVersion)
		c.Next()
	}
}

// RequireRole ensures the authenticated user holds one of the permitted roles.
func RequireRole(allowedRoles ...models.UserRole) gin.HandlerFunc {
	allowed := make(map[models.UserRole]struct{}, len(allowedRoles))
	for _, role := range allowedRoles {
		allowed[role] = struct{}{}
	}

	return func(c *gin.Context) {
		role, ok := GetAuthUserRole(c)
		if !ok || !role.IsValid() {
			abortWithAuthError(c, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "Authentication required")
			return
		}

		if _, permitted := allowed[role]; !permitted {
			abortWithAuthError(c, http.StatusForbidden, "INSUFFICIENT_PERMISSIONS", "You do not have permission to access this resource")
			return
		}

		c.Next()
	}
}

// GetAuthUserID retrieves the authenticated user's UUID from gin.Context.
func GetAuthUserID(c *gin.Context) (uuid.UUID, bool) {
	val, exists := c.Get(ContextKeyUserID)
	if !exists {
		return uuid.Nil, false
	}
	id, ok := val.(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// GetAuthUserRole retrieves the authenticated user's live role from gin.Context.
func GetAuthUserRole(c *gin.Context) (models.UserRole, bool) {
	val, exists := c.Get(ContextKeyUserRole)
	if !exists {
		return "", false
	}
	role, ok := val.(models.UserRole)
	return role, ok && role.IsValid()
}

// GetAuthTokenVersion retrieves the authenticated user's verified token_version from gin.Context.
func GetAuthTokenVersion(c *gin.Context) (int, bool) {
	val, exists := c.Get(ContextKeyTokenVersion)
	if !exists {
		return 0, false
	}
	tv, ok := val.(int)
	return tv, ok && tv >= 1
}

func extractBearerToken(header string) (string, bool) {
	trimmed := strings.TrimSpace(header)
	if len(trimmed) < 7 || !strings.EqualFold(trimmed[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(trimmed[7:])
	if token == "" {
		return "", false
	}
	return token, true
}

func abortWithAuthError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, dto.ErrorResponse{
		Error: dto.ErrorBody{
			Code:    code,
			Message: message,
		},
		RequestID: c.GetString("request_id"),
	})
}

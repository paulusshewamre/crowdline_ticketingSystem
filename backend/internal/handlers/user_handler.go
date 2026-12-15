package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
)

// UserService defines the administrative user operations required by UserHandler.
// *services.UserService satisfies this interface implicitly.
type UserService interface {
	ListUsers(ctx context.Context, query dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error)
	UpdateUserStatus(ctx context.Context, actorAdminID uuid.UUID, targetUserID uuid.UUID, isActive bool, ipAddress string) (dto.UserResponse, error)
}

// UserHandler exposes administrative user management endpoints (§15.1).
type UserHandler struct {
	userService UserService
}

// NewUserHandler constructs a UserHandler.
func NewUserHandler(userService UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

// ListUsers godoc
// @Summary List and filter platform users (Admin only)
// @Tags Admin Users
// @Security BearerAuth
// @Produce json
// @Param role query string false "Filter by role (ADMIN, ORGANIZER, CUSTOMER)"
// @Param is_active query bool false "Filter by active status (true or false)"
// @Param q query string false "Search by full_name or email"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.UserResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/users [get]
func (h *UserHandler) ListUsers(c *gin.Context) {
	var query dto.AdminUsersQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid query parameters", nil)
		return
	}

	users, pagination, err := h.userService.ListUsers(c.Request.Context(), query)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, users, pagination)
}

// UpdateUserStatus godoc
// @Summary Activate or deactivate a user account (Admin only)
// @Tags Admin Users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Target User UUID"
// @Param request body dto.UpdateUserStatusRequest true "Account status update payload"
// @Success 200 {object} dto.SuccessResponse{data=dto.UserResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/admin/users/{id}/status [patch]
func (h *UserHandler) UpdateUserStatus(c *gin.Context) {
	actorAdminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	targetUserID, err := uuid.Parse(c.Param("id"))
	if err != nil || targetUserID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_USER_ID", "User ID must be a valid UUID", map[string]string{"field": "id"})
		return
	}

	var req dto.UpdateUserStatusRequest
	if !bindJSON(c, &req) {
		return
	}
	if req.IsActive == nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "is_active is required", map[string]string{"field": "is_active"})
		return
	}

	updated, err := h.userService.UpdateUserStatus(
		c.Request.Context(),
		actorAdminID,
		targetUserID,
		*req.IsActive,
		c.ClientIP(),
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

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

// NotificationService defines user-scoped notification operations required by NotificationHandler.
type NotificationService interface {
	ListMyNotifications(ctx context.Context, userID uuid.UUID, query dto.NotificationsQuery) (dto.NotificationListData, dto.Pagination, error)
	MarkAsRead(ctx context.Context, userID uuid.UUID, notificationID uuid.UUID) (dto.NotificationResponse, error)
}

// NotificationHandler exposes authenticated in-app notification endpoints (§15.5).
type NotificationHandler struct {
	notificationService NotificationService
}

// NewNotificationHandler constructs a NotificationHandler.
func NewNotificationHandler(notificationService NotificationService) *NotificationHandler {
	return &NotificationHandler{notificationService: notificationService}
}

// ListMyNotifications godoc
// @Summary List authenticated user's in-app notifications
// @Tags Notifications
// @Security BearerAuth
// @Produce json
// @Param is_read query bool false "Filter by read status (true or false)"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=dto.NotificationListData,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Router /api/v1/notifications [get]
func (h *NotificationHandler) ListMyNotifications(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var query dto.NotificationsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid query parameters", nil)
		return
	}

	data, pagination, err := h.notificationService.ListMyNotifications(c.Request.Context(), userID, query)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, data, pagination)
}

// MarkNotificationRead godoc
// @Summary Mark an owned notification as read
// @Tags Notifications
// @Security BearerAuth
// @Produce json
// @Param id path string true "Notification UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.NotificationResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/notifications/{id}/read [patch]
func (h *NotificationHandler) MarkNotificationRead(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	notifID, err := uuid.Parse(c.Param("id"))
	if err != nil || notifID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_NOTIFICATION_ID", "Notification ID must be a valid UUID", map[string]string{"field": "id"})
		return
	}

	updated, err := h.notificationService.MarkAsRead(c.Request.Context(), userID, notifID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

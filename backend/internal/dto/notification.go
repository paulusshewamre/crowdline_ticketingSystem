package dto

import (
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

// NotificationResponse is the client-safe representation of an in-app notification (§15.5).
type NotificationResponse struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Type      string    `json:"type"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

// ToNotificationResponse converts a domain Notification into a DTO.
func ToNotificationResponse(n *models.Notification) NotificationResponse {
	if n == nil {
		return NotificationResponse{}
	}
	return NotificationResponse{
		ID:        n.ID,
		Title:     n.Title,
		Message:   n.Message,
		Type:      n.Type,
		IsRead:    n.IsRead,
		CreatedAt: n.CreatedAt,
	}
}

// ToNotificationResponses converts a slice of domain notifications into a non-nil DTO slice.
func ToNotificationResponses(items []models.Notification) []NotificationResponse {
	out := make([]NotificationResponse, 0, len(items))
	for i := range items {
		out = append(out, ToNotificationResponse(&items[i]))
	}
	return out
}

// NotificationsQuery represents query parameters for GET /api/v1/notifications (§15.5).
type NotificationsQuery struct {
	IsRead string `form:"is_read"`
	Page   int    `form:"page"`
	Limit  int    `form:"limit"`
}

// NotificationListData wraps user notifications alongside the total unread count (§15.5).
type NotificationListData struct {
	Notifications []NotificationResponse `json:"notifications"`
	UnreadCount   int64                  `json:"unread_count"`
}

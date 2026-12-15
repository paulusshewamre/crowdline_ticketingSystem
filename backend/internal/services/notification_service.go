package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/repositories"
)

const (
	defaultNotificationsPage  = 1
	defaultNotificationsLimit = 20
	maxNotificationsLimit     = 100
)

// NotificationService implements FR-16 user-scoped in-app notification listing and read-state updates (§15.5).
type NotificationService struct {
	notifRepo repositories.NotificationRepository
}

// NewNotificationService constructs a NotificationService after validating its dependencies.
func NewNotificationService(notifRepo repositories.NotificationRepository) (*NotificationService, error) {
	if notifRepo == nil {
		return nil, fmt.Errorf("notifRepo cannot be nil")
	}
	return &NotificationService{notifRepo: notifRepo}, nil
}

// ListMyNotifications returns paginated notifications and total unread_count for the authenticated user (§15.5).
func (s *NotificationService) ListMyNotifications(
	ctx context.Context,
	userID uuid.UUID,
	query dto.NotificationsQuery,
) (dto.NotificationListData, dto.Pagination, error) {
	if userID == uuid.Nil {
		return dto.NotificationListData{}, dto.Pagination{}, domain.ErrUnauthorized
	}

	page := query.Page
	if page == 0 {
		page = defaultNotificationsPage
	} else if page < 0 {
		return dto.NotificationListData{}, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGE",
			"Page must be greater than or equal to 1",
			map[string]string{"field": "page"},
		)
	}

	limit := query.Limit
	if limit == 0 {
		limit = defaultNotificationsLimit
	} else if limit < 0 || limit > maxNotificationsLimit {
		return dto.NotificationListData{}, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_LIMIT",
			fmt.Sprintf("Limit must be between 1 and %d", maxNotificationsLimit),
			map[string]string{"field": "limit"},
		)
	}

	var isReadPtr *bool
	if rawIsRead := strings.ToLower(strings.TrimSpace(query.IsRead)); rawIsRead != "" {
		switch rawIsRead {
		case "true":
			v := true
			isReadPtr = &v
		case "false":
			v := false
			isReadPtr = &v
		default:
			return dto.NotificationListData{}, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_IS_READ_FILTER",
				"is_read filter must be 'true' or 'false'",
				map[string]string{"field": "is_read"},
			)
		}
	}

	items, total, err := s.notifRepo.ListByUserID(ctx, userID, repositories.NotificationListFilter{
		IsRead: isReadPtr,
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		return dto.NotificationListData{}, dto.Pagination{}, err
	}

	unreadCount, err := s.notifRepo.CountUnreadByUserID(ctx, userID)
	if err != nil {
		return dto.NotificationListData{}, dto.Pagination{}, err
	}

	var totalPages int64
	if total > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}

	return dto.NotificationListData{
			Notifications: dto.ToNotificationResponses(items),
			UnreadCount:   unreadCount,
		}, dto.Pagination{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		}, nil
}

// MarkAsRead marks a notification as read if owned by userID (403 if owned by another user, 404 if missing).
func (s *NotificationService) MarkAsRead(
	ctx context.Context,
	userID uuid.UUID,
	notificationID uuid.UUID,
) (dto.NotificationResponse, error) {
	if userID == uuid.Nil {
		return dto.NotificationResponse{}, domain.ErrUnauthorized
	}
	if notificationID == uuid.Nil {
		return dto.NotificationResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_NOTIFICATION_ID",
			"Notification ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	updated, err := s.notifRepo.MarkReadByID(ctx, notificationID, userID)
	if err != nil {
		return dto.NotificationResponse{}, err
	}

	return dto.ToNotificationResponse(updated), nil
}

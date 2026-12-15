package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type gormNotificationRepository struct {
	db *gorm.DB
}

// NewNotificationRepository returns a PostgreSQL/GORM-backed NotificationRepository.
func NewNotificationRepository(db *gorm.DB) NotificationRepository {
	return &gormNotificationRepository{db: db}
}

func (r *gormNotificationRepository) Create(ctx context.Context, notification *models.Notification) error {
	db := database.DBFromContext(ctx, r.db)
	return db.Create(notification).Error
}

func (r *gormNotificationRepository) ListByUserID(
	ctx context.Context,
	userID uuid.UUID,
	filter NotificationListFilter,
) ([]models.Notification, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	db := database.DBFromContext(ctx, r.db)

	query := db.Model(&models.Notification{}).Where("user_id = ?", userID)
	if filter.IsRead != nil {
		query = query.Where("is_read = ?", *filter.IsRead)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []models.Notification
	if err := query.
		Order("created_at DESC, id ASC").
		Limit(limit).
		Offset(offset).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (r *gormNotificationRepository) CountUnreadByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	db := database.DBFromContext(ctx, r.db)
	var count int64
	err := db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = FALSE", userID).
		Count(&count).Error
	return count, err
}

// GetByIDAndUserID fetches a notification only if it belongs to userID.
func (r *gormNotificationRepository) GetByIDAndUserID(ctx context.Context, id, userID uuid.UUID) (*models.Notification, error) {
	db := database.DBFromContext(ctx, r.db)
	var item models.Notification
	if err := db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "NOTIFICATION_NOT_FOUND", "Notification not found", nil)
		}
		return nil, err
	}
	return &item, nil
}

// MarkReadByID enforces user ownership directly in SQL (`WHERE id = ? AND user_id = ?`).
// Returns ErrForbidden (403) if the notification exists under a different user, or ErrNotFound (404) if absent.
func (r *gormNotificationRepository) MarkReadByID(ctx context.Context, id, userID uuid.UUID) (*models.Notification, error) {
	db := database.DBFromContext(ctx, r.db)
	res := db.Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("is_read", true)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		var existing models.Notification
		checkErr := db.Model(&models.Notification{}).
			Select("user_id").
			Where("id = ?", id).
			Take(&existing).Error
		if checkErr == nil {
			return nil, domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not have permission to modify this notification", nil)
		}
		if errors.Is(checkErr, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "NOTIFICATION_NOT_FOUND", "Notification not found", nil)
		}
		return nil, checkErr
	}
	return r.GetByIDAndUserID(ctx, id, userID)
}

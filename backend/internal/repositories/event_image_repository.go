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

// GormEventImageRepository implements EventImageRepository against PostgreSQL.
type GormEventImageRepository struct {
	db *gorm.DB
}

func NewEventImageRepository(db *gorm.DB) *GormEventImageRepository {
	return &GormEventImageRepository{db: db}
}

func (r *GormEventImageRepository) Create(ctx context.Context, img *models.EventImage) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(img).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GormEventImageRepository) ListByEventID(ctx context.Context, eventID uuid.UUID) ([]models.EventImage, error) {
	db := database.DBFromContext(ctx, r.db)
	var imgs []models.EventImage
	err := db.Where("event_id = ?", eventID).
		Order("is_primary DESC, uploaded_at ASC, id ASC").
		Find(&imgs).Error
	if err != nil {
		return nil, err
	}
	return imgs, nil
}

func (r *GormEventImageRepository) CountByEventID(ctx context.Context, eventID uuid.UUID) (int64, error) {
	db := database.DBFromContext(ctx, r.db)
	var count int64
	if err := db.Model(&models.EventImage{}).Where("event_id = ?", eventID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *GormEventImageRepository) GetByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) (*models.EventImage, error) {
	db := database.DBFromContext(ctx, r.db)
	var img models.EventImage
	err := db.Where("id = ? AND event_id = ?", id, eventID).First(&img).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &img, nil
}

// SetPrimary atomically designates imageID as the sole primary image for eventID (uq_event_images_primary).
func (r *GormEventImageRepository) SetPrimary(ctx context.Context, eventID, imageID uuid.UUID) error {
	if _, err := r.GetByIDAndEventID(ctx, imageID, eventID); err != nil {
		return err
	}

	db := database.DBFromContext(ctx, r.db)
	// Reset existing primary rows before setting the target row so PostgreSQL's
	// per-row partial unique index (uq_event_images_primary) cannot trip on heap scan order.
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`UPDATE event_images SET is_primary = FALSE WHERE event_id = ? AND is_primary = TRUE`,
			eventID,
		).Error; err != nil {
			return translateEventPGError(err)
		}

		res := tx.Exec(
			`UPDATE event_images SET is_primary = TRUE WHERE id = ? AND event_id = ?`,
			imageID,
			eventID,
		)
		if res.Error != nil {
			return translateEventPGError(res.Error)
		}
		if res.RowsAffected == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}

func (r *GormEventImageRepository) DeleteByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) error {
	db := database.DBFromContext(ctx, r.db)
	res := db.Where("id = ? AND event_id = ?", id, eventID).Delete(&models.EventImage{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

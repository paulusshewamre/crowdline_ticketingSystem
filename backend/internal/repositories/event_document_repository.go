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

// GormEventDocumentRepository implements EventDocumentRepository against PostgreSQL.
type GormEventDocumentRepository struct {
	db *gorm.DB
}

func NewEventDocumentRepository(db *gorm.DB) *GormEventDocumentRepository {
	return &GormEventDocumentRepository{db: db}
}

func (r *GormEventDocumentRepository) Create(ctx context.Context, doc *models.EventDocument) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(doc).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GormEventDocumentRepository) ListByEventID(ctx context.Context, eventID uuid.UUID) ([]models.EventDocument, error) {
	db := database.DBFromContext(ctx, r.db)
	var docs []models.EventDocument
	err := db.Where("event_id = ?", eventID).
		Order("uploaded_at DESC, id ASC").
		Find(&docs).Error
	if err != nil {
		return nil, err
	}
	return docs, nil
}

func (r *GormEventDocumentRepository) CountByEventID(ctx context.Context, eventID uuid.UUID) (int64, error) {
	db := database.DBFromContext(ctx, r.db)
	var count int64
	if err := db.Model(&models.EventDocument{}).Where("event_id = ?", eventID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *GormEventDocumentRepository) GetByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) (*models.EventDocument, error) {
	db := database.DBFromContext(ctx, r.db)
	var doc models.EventDocument
	err := db.Where("id = ? AND event_id = ?", id, eventID).First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &doc, nil
}

func (r *GormEventDocumentRepository) DeleteByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) error {
	db := database.DBFromContext(ctx, r.db)
	res := db.Where("id = ? AND event_id = ?", id, eventID).Delete(&models.EventDocument{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

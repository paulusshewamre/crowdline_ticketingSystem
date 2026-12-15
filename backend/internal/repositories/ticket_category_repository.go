package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

// GormTicketCategoryRepository implements TicketCategoryRepository against PostgreSQL.
type GormTicketCategoryRepository struct {
	db *gorm.DB
}

func NewTicketCategoryRepository(db *gorm.DB) *GormTicketCategoryRepository {
	return &GormTicketCategoryRepository{db: db}
}

func (r *GormTicketCategoryRepository) Create(ctx context.Context, category *models.TicketCategory) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(category).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GormTicketCategoryRepository) ListByEventID(ctx context.Context, eventID uuid.UUID, includeInactive bool) ([]models.TicketCategory, error) {
	db := database.DBFromContext(ctx, r.db)
	q := db.Where("event_id = ?", eventID)
	if !includeInactive {
		q = q.Where("is_active = TRUE")
	}

	var categories []models.TicketCategory
	if err := q.Order("created_at ASC, id ASC").Find(&categories).Error; err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *GormTicketCategoryRepository) CountActiveByEventID(ctx context.Context, eventID uuid.UUID) (int64, error) {
	db := database.DBFromContext(ctx, r.db)
	var count int64
	err := db.Model(&models.TicketCategory{}).
		Where("event_id = ? AND is_active = TRUE", eventID).
		Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (r *GormTicketCategoryRepository) GetByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) (*models.TicketCategory, error) {
	db := database.DBFromContext(ctx, r.db)
	var category models.TicketCategory
	err := db.Where("id = ? AND event_id = ?", id, eventID).First(&category).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &category, nil
}

func (r *GormTicketCategoryRepository) GetByIDAndEventIDForUpdate(ctx context.Context, id, eventID uuid.UUID) (*models.TicketCategory, error) {
	db := database.DBFromContext(ctx, r.db)
	var category models.TicketCategory
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND event_id = ?", id, eventID).
		First(&category).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &category, nil
}

func (r *GormTicketCategoryRepository) Update(ctx context.Context, category *models.TicketCategory) (*models.TicketCategory, error) {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Save(category).Error; err != nil {
		return nil, translateEventPGError(err)
	}
	return r.GetByIDAndEventID(ctx, category.ID, category.EventID)
}

func (r *GormTicketCategoryRepository) SumAllocatedByEventID(ctx context.Context, eventID uuid.UUID) (int64, error) {
	db := database.DBFromContext(ctx, r.db)
	var total int64
	err := db.Model(&models.TicketCategory{}).
		Select("COALESCE(SUM(total_quantity), 0)").
		Where("event_id = ?", eventID).
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}

func (r *GormTicketCategoryRepository) HasHistoricalReferences(ctx context.Context, categoryID uuid.UUID) (bool, error) {
	db := database.DBFromContext(ctx, r.db)
	var exists bool
	err := db.Raw(
		`SELECT (
			EXISTS (SELECT 1 FROM reservation_items WHERE ticket_category_id = ?)
			OR EXISTS (SELECT 1 FROM order_items WHERE ticket_category_id = ?)
		)`,
		categoryID,
		categoryID,
	).Scan(&exists).Error
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (r *GormTicketCategoryRepository) DeleteByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) error {
	db := database.DBFromContext(ctx, r.db)
	res := db.Where("id = ? AND event_id = ?", id, eventID).Delete(&models.TicketCategory{})
	if res.Error != nil {
		return translateEventPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

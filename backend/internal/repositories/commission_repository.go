package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"daftech/backend/internal/database"
	"daftech/backend/internal/domain"
	"daftech/backend/internal/models"
)

type GORMCommissionRepository struct {
	db *gorm.DB
}

func NewCommissionRepository(db *gorm.DB) *GORMCommissionRepository {
	return &GORMCommissionRepository{db: db}
}

func (r *GORMCommissionRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func (r *GORMCommissionRepository) EnsureDefaultGlobalRule(ctx context.Context, defaultRate string) (*models.CommissionRule, error) {
	conn := r.conn(ctx)

	var existing models.CommissionRule
	err := conn.
		Where("scope_type = ? AND is_active = TRUE", models.CommissionScopeGlobal).
		Order("created_at ASC").
		First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	rule := models.CommissionRule{
		ScopeType: models.CommissionScopeGlobal,
		Rate:      defaultRate,
		IsActive:  true,
	}
	if err := conn.Create(&rule).Error; err != nil {
		var created models.CommissionRule
		if fetchErr := conn.
			Where("scope_type = ? AND is_active = TRUE", models.CommissionScopeGlobal).
			Order("created_at ASC").
			First(&created).Error; fetchErr == nil {
			return &created, nil
		}
		return nil, translateEventPGError(err)
	}
	return &rule, nil
}

// ResolveActiveRule resolves commission rules with precedence EVENT > ORGANIZER > GLOBAL.
func (r *GORMCommissionRepository) ResolveActiveRule(ctx context.Context, eventID, organizerID uuid.UUID) (*models.CommissionRule, error) {
	conn := r.conn(ctx)

	var eventRule models.CommissionRule
	err := conn.
		Where("scope_type = ? AND event_id = ? AND is_active = TRUE", models.CommissionScopeEvent, eventID).
		Order("created_at DESC").
		First(&eventRule).Error
	if err == nil {
		return &eventRule, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var orgRule models.CommissionRule
	err = conn.
		Where("scope_type = ? AND organizer_id = ? AND is_active = TRUE", models.CommissionScopeOrganizer, organizerID).
		Order("created_at DESC").
		First(&orgRule).Error
	if err == nil {
		return &orgRule, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var globalRule models.CommissionRule
	err = conn.
		Where("scope_type = ? AND is_active = TRUE", models.CommissionScopeGlobal).
		Order("created_at ASC").
		First(&globalRule).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &globalRule, nil
}

func (r *GORMCommissionRepository) CreateRecord(ctx context.Context, record *models.CommissionRecord) error {
	if err := r.conn(ctx).Create(record).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GORMCommissionRepository) GetByOrderID(ctx context.Context, orderID uuid.UUID) (*models.CommissionRecord, error) {
	var rec models.CommissionRecord
	err := r.conn(ctx).Where("order_id = ?", orderID).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &rec, nil
}

package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type GORMCommissionRepository struct {
	db  *gorm.DB
	now func() time.Time
}

func NewCommissionRepository(db *gorm.DB) *GORMCommissionRepository {
	return &GORMCommissionRepository{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
	}
}

func (r *GORMCommissionRepository) WithClock(now func() time.Time) *GORMCommissionRepository {
	if now != nil {
		r.now = now
	}
	return r
}

func (r *GORMCommissionRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func translateCommissionPGError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return domain.NewError(domain.ErrConflict, "COMMISSION_RULE_CONFLICT", "An active commission rule already exists for this target", nil)
		case "23514":
			return domain.NewError(domain.ErrValidation, "INVALID_COMMISSION_RULE", "Commission rule violates scope or rate constraint", nil)
		case "23503":
			return domain.NewError(domain.ErrNotFound, "COMMISSION_TARGET_NOT_FOUND", "Referenced commission rule target was not found", nil)
		}
	}
	return translateEventPGError(err)
}

func advisoryLockKey(scopeType models.CommissionScopeType, organizerID, eventID *uuid.UUID) int64 {
	var keyStr string
	switch scopeType {
	case models.CommissionScopeGlobal:
		keyStr = "commission_rule:GLOBAL"
	case models.CommissionScopeOrganizer:
		var idStr string
		if organizerID != nil {
			idStr = organizerID.String()
		}
		keyStr = "commission_rule:ORGANIZER:" + idStr
	case models.CommissionScopeEvent:
		var idStr string
		if eventID != nil {
			idStr = eventID.String()
		}
		keyStr = "commission_rule:EVENT:" + idStr
	default:
		keyStr = fmt.Sprintf("commission_rule:%s", strings.ToUpper(string(scopeType)))
	}
	sum := sha256.Sum256([]byte(keyStr))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

func (r *GORMCommissionRepository) LockRuleTarget(
	ctx context.Context,
	scopeType models.CommissionScopeType,
	organizerID, eventID *uuid.UUID,
) error {
	conn := r.conn(ctx)
	var dialect string
	if conn != nil && conn.Dialector != nil {
		dialect = conn.Dialector.Name()
	}
	if dialect == "postgres" {
		lockKey := advisoryLockKey(scopeType, organizerID, eventID)
		if err := conn.Exec("SELECT pg_advisory_xact_lock(?)", lockKey).Error; err != nil {
			return translateCommissionPGError(err)
		}
	}
	return nil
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
		return nil, translateCommissionPGError(err)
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
		return translateCommissionPGError(err)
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

func (r *GORMCommissionRepository) ListRules(ctx context.Context, filter CommissionRuleListFilter) ([]CommissionRuleRecord, int64, error) {
	conn := r.conn(ctx)

	base := conn.Table("commission_rules AS cr").
		Joins("LEFT JOIN organizer_profiles AS op ON op.id = cr.organizer_id").
		Joins("LEFT JOIN events AS ev ON ev.id = cr.event_id")

	if filter.ScopeType != nil {
		base = base.Where("cr.scope_type = ?", *filter.ScopeType)
	}
	if filter.IsActive != nil {
		base = base.Where("cr.is_active = ?", *filter.IsActive)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset64 := (int64(page) - 1) * int64(limit)
	offset := int(offset64)

	type row struct {
		ID          uuid.UUID                  `gorm:"column:id"`
		ScopeType   models.CommissionScopeType `gorm:"column:scope_type"`
		OrganizerID *uuid.UUID                 `gorm:"column:organizer_id"`
		EventID     *uuid.UUID                 `gorm:"column:event_id"`
		Rate        string                     `gorm:"column:rate"`
		IsActive    bool                       `gorm:"column:is_active"`
		CreatedBy   *uuid.UUID                 `gorm:"column:created_by"`
		CreatedAt   time.Time                  `gorm:"column:created_at"`
		UpdatedAt   time.Time                  `gorm:"column:updated_at"`
		TargetName  string                     `gorm:"column:target_name"`
	}

	var rows []row
	err := base.
		Select(`
			cr.id, cr.scope_type, cr.organizer_id, cr.event_id, cr.rate, cr.is_active,
			cr.created_by, cr.created_at, cr.updated_at,
			CASE
				WHEN cr.scope_type = 'GLOBAL' THEN 'Platform Global'
				WHEN cr.scope_type = 'ORGANIZER' THEN COALESCE(op.organization_name, '')
				WHEN cr.scope_type = 'EVENT' THEN COALESCE(ev.name, '')
				ELSE ''
			END AS target_name
		`).
		Order("cr.is_active DESC, cr.created_at DESC, cr.id DESC").
		Limit(limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	out := make([]CommissionRuleRecord, 0, len(rows))
	for _, item := range rows {
		out = append(out, CommissionRuleRecord{
			Rule: models.CommissionRule{
				ID:          item.ID,
				ScopeType:   item.ScopeType,
				OrganizerID: item.OrganizerID,
				EventID:     item.EventID,
				Rate:        item.Rate,
				IsActive:    item.IsActive,
				CreatedBy:   item.CreatedBy,
				CreatedAt:   item.CreatedAt,
				UpdatedAt:   item.UpdatedAt,
			},
			TargetName: item.TargetName,
		})
	}
	return out, total, nil
}

func (r *GORMCommissionRepository) GetRuleByID(ctx context.Context, id uuid.UUID) (*CommissionRuleRecord, error) {
	type row struct {
		ID          uuid.UUID                  `gorm:"column:id"`
		ScopeType   models.CommissionScopeType `gorm:"column:scope_type"`
		OrganizerID *uuid.UUID                 `gorm:"column:organizer_id"`
		EventID     *uuid.UUID                 `gorm:"column:event_id"`
		Rate        string                     `gorm:"column:rate"`
		IsActive    bool                       `gorm:"column:is_active"`
		CreatedBy   *uuid.UUID                 `gorm:"column:created_by"`
		CreatedAt   time.Time                  `gorm:"column:created_at"`
		UpdatedAt   time.Time                  `gorm:"column:updated_at"`
		TargetName  string                     `gorm:"column:target_name"`
	}

	var item row
	err := r.conn(ctx).
		Table("commission_rules AS cr").
		Joins("LEFT JOIN organizer_profiles AS op ON op.id = cr.organizer_id").
		Joins("LEFT JOIN events AS ev ON ev.id = cr.event_id").
		Select(`
			cr.id, cr.scope_type, cr.organizer_id, cr.event_id, cr.rate, cr.is_active,
			cr.created_by, cr.created_at, cr.updated_at,
			CASE
				WHEN cr.scope_type = 'GLOBAL' THEN 'Platform Global'
				WHEN cr.scope_type = 'ORGANIZER' THEN COALESCE(op.organization_name, '')
				WHEN cr.scope_type = 'EVENT' THEN COALESCE(ev.name, '')
				ELSE ''
			END AS target_name
		`).
		Where("cr.id = ?", id).
		Take(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	if item.ID == uuid.Nil {
		return nil, domain.ErrNotFound
	}

	return &CommissionRuleRecord{
		Rule: models.CommissionRule{
			ID:          item.ID,
			ScopeType:   item.ScopeType,
			OrganizerID: item.OrganizerID,
			EventID:     item.EventID,
			Rate:        item.Rate,
			IsActive:    item.IsActive,
			CreatedBy:   item.CreatedBy,
			CreatedAt:   item.CreatedAt,
			UpdatedAt:   item.UpdatedAt,
		},
		TargetName: item.TargetName,
	}, nil
}

func (r *GORMCommissionRepository) GetRuleByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.CommissionRule, error) {
	var rule models.CommissionRule
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&rule).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &rule, nil
}

func (r *GORMCommissionRepository) LockActiveRuleForTarget(
	ctx context.Context,
	scopeType models.CommissionScopeType,
	organizerID, eventID *uuid.UUID,
) (*models.CommissionRule, error) {
	q := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("scope_type = ? AND is_active = TRUE", scopeType)

	switch scopeType {
	case models.CommissionScopeGlobal:
		q = q.Where("organizer_id IS NULL AND event_id IS NULL")
	case models.CommissionScopeOrganizer:
		q = q.Where("organizer_id = ? AND event_id IS NULL", *organizerID)
	case models.CommissionScopeEvent:
		q = q.Where("event_id = ? AND organizer_id IS NULL", *eventID)
	}

	var rule models.CommissionRule
	err := q.Order("created_at DESC").First(&rule).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rule, nil
}

func (r *GORMCommissionRepository) DeactivateRule(ctx context.Context, id uuid.UUID) error {
	res := r.conn(ctx).
		Model(&models.CommissionRule{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"is_active":  false,
			"updated_at": r.now(),
		})
	if res.Error != nil {
		return translateCommissionPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *GORMCommissionRepository) ActivateRule(ctx context.Context, id uuid.UUID) error {
	res := r.conn(ctx).
		Model(&models.CommissionRule{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"is_active":  true,
			"updated_at": r.now(),
		})
	if res.Error != nil {
		return translateCommissionPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *GORMCommissionRepository) CreateRule(ctx context.Context, rule *models.CommissionRule) (*models.CommissionRule, error) {
	if err := r.conn(ctx).Create(rule).Error; err != nil {
		return nil, translateCommissionPGError(err)
	}
	return rule, nil
}

func (r *GORMCommissionRepository) UpdateRuleRate(ctx context.Context, id uuid.UUID, rate string) (*models.CommissionRule, error) {
	res := r.conn(ctx).
		Model(&models.CommissionRule{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"rate":       rate,
			"updated_at": r.now(),
		})
	if res.Error != nil {
		return nil, translateCommissionPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetRuleByIDForUpdate(ctx, id)
}

func (r *GORMCommissionRepository) CountActiveGlobalRules(ctx context.Context) (int64, error) {
	var count int64
	err := r.conn(ctx).
		Model(&models.CommissionRule{}).
		Where("scope_type = ? AND is_active = TRUE", models.CommissionScopeGlobal).
		Count(&count).Error
	return count, err
}

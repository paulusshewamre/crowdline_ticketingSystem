package repositories

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/models"
)

type pgAuditLogRepository struct {
	db *gorm.DB
}

// NewAuditLogRepository constructs an append-only PostgreSQL AuditLogRepository (DEC-32).
func NewAuditLogRepository(db *gorm.DB) AuditLogRepository {
	return &pgAuditLogRepository{db: db}
}

// NewAuditLogQueryRepository constructs a read-only PostgreSQL AuditLogQueryRepository (FR-18, DEC-32).
func NewAuditLogQueryRepository(db *gorm.DB) AuditLogQueryRepository {
	return &pgAuditLogRepository{db: db}
}

func (r *pgAuditLogRepository) Create(ctx context.Context, entry *models.AuditLog) error {
	if len(entry.Details) == 0 {
		entry.Details = nil
	}
	if entry.IPAddress != nil && strings.TrimSpace(*entry.IPAddress) == "" {
		entry.IPAddress = nil
	}

	db := database.DBFromContext(ctx, r.db)
	if db == nil {
		return fmt.Errorf("audit log repository database is nil")
	}
	return db.Create(entry).Error
}

func (r *pgAuditLogRepository) List(ctx context.Context, filter AuditLogListFilter) ([]AuditLogRecord, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	base := r.db
	if ctxDB := database.DBFromContext(ctx, r.db); ctxDB != nil {
		base = ctxDB
	}
	if base == nil {
		return nil, 0, fmt.Errorf("audit log repository database is nil")
	}

	q := base.Table("audit_logs AS al").
		Joins("LEFT JOIN users AS u ON u.id = al.user_id")

	if et := strings.TrimSpace(filter.EntityType); et != "" {
		q = q.Where("LOWER(al.entity_type) = LOWER(?)", et)
	}
	if act := strings.TrimSpace(filter.Action); act != "" {
		q = q.Where("UPPER(al.action) = UPPER(?)", act)
	}
	if filter.UserID != nil {
		q = q.Where("al.user_id = ?", *filter.UserID)
	}
	if filter.From != nil {
		q = q.Where("al.created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		q = q.Where("al.created_at <= ?", *filter.To)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	type row struct {
		ID         uuid.UUID  `gorm:"column:id"`
		UserID     *uuid.UUID `gorm:"column:user_id"`
		Action     string     `gorm:"column:action"`
		EntityType string     `gorm:"column:entity_type"`
		EntityID   *uuid.UUID `gorm:"column:entity_id"`
		Details    []byte     `gorm:"column:details"`
		IPAddress  *string    `gorm:"column:ip_address"`
		CreatedAt  time.Time  `gorm:"column:created_at"`
		ActorName  *string    `gorm:"column:actor_name"`
		ActorEmail *string    `gorm:"column:actor_email"`
		ActorRole  *string    `gorm:"column:actor_role"`
	}

	var rows []row
	if err := q.
		Select(`
			al.id, al.user_id, al.action, al.entity_type, al.entity_id,
			al.details, HOST(al.ip_address) AS ip_address, al.created_at,
			u.full_name AS actor_name, u.email AS actor_email, u.role AS actor_role
		`).
		Order("al.created_at DESC, al.id DESC").
		Limit(limit).
		Offset(offset).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	out := make([]AuditLogRecord, 0, len(rows))
	for _, item := range rows {
		out = append(out, AuditLogRecord{
			Entry: models.AuditLog{
				ID:         item.ID,
				UserID:     item.UserID,
				Action:     item.Action,
				EntityType: item.EntityType,
				EntityID:   item.EntityID,
				Details:    item.Details,
				IPAddress:  item.IPAddress,
				CreatedAt:  item.CreatedAt,
			},
			ActorName:  item.ActorName,
			ActorEmail: item.ActorEmail,
			ActorRole:  item.ActorRole,
		})
	}
	return out, total, nil
}

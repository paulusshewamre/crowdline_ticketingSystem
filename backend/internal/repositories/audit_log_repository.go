package repositories

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"daftech/backend/internal/database"
	"daftech/backend/internal/models"
)

type pgAuditLogRepository struct {
	db *gorm.DB
}

// NewAuditLogRepository constructs an append-only PostgreSQL AuditLogRepository (DEC-32).
func NewAuditLogRepository(db *gorm.DB) AuditLogRepository {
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
	return db.Create(entry).Error
}

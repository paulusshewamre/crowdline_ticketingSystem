package models

import (
	"time"

	"github.com/google/uuid"
)

// AuditLog maps to the append-only `audit_logs` table in migration 000001_initial_schema.
type AuditLog struct {
	ID         uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID     *uuid.UUID `gorm:"type:uuid"`
	Action     string     `gorm:"type:varchar(100);not null"`
	EntityType string     `gorm:"type:varchar(100);not null"`
	EntityID   *uuid.UUID `gorm:"type:uuid"`
	Details    []byte     `gorm:"type:jsonb"`
	IPAddress  *string    `gorm:"type:inet"`
	CreatedAt  time.Time  `gorm:"type:timestamptz;not null;default:now()"`
}

func (AuditLog) TableName() string {
	return "audit_logs"
}

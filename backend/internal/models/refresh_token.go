package models

import (
	"time"

	"github.com/google/uuid"
)

const (
	RevokeReasonRotated         = "ROTATED"
	RevokeReasonLogout          = "LOGOUT"
	RevokeReasonReuseDetected   = "REUSE_DETECTED"
	RevokeReasonUserDeactivated = "USER_DEACTIVATED"
	RevokeReasonPasswordChanged = "PASSWORD_CHANGED"
)

// RefreshToken maps to the `refresh_tokens` table in migration 000001_initial_schema.
type RefreshToken struct {
	ID            uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID        uuid.UUID  `gorm:"type:uuid;not null"`
	FamilyID      uuid.UUID  `gorm:"type:uuid;not null"`
	ParentTokenID *uuid.UUID `gorm:"type:uuid"`
	TokenHash     string     `gorm:"type:text;not null;uniqueIndex" json:"-"`
	ExpiresAt     time.Time  `gorm:"type:timestamptz;not null"`
	UsedAt        *time.Time `gorm:"type:timestamptz"`
	RevokedAt     *time.Time `gorm:"type:timestamptz"`
	RevokeReason  *string    `gorm:"type:varchar(50)"`
	CreatedAt     time.Time  `gorm:"type:timestamptz;not null;default:now()"`
}

func (RefreshToken) TableName() string {
	return "refresh_tokens"
}

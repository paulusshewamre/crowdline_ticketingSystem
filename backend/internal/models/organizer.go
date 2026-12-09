package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on these models.

type ApprovalStatus string

const (
	ApprovalStatusPending  ApprovalStatus = "PENDING"
	ApprovalStatusApproved ApprovalStatus = "APPROVED"
	ApprovalStatusRejected ApprovalStatus = "REJECTED"
)

func (s ApprovalStatus) IsValid() bool {
	switch s {
	case ApprovalStatusPending, ApprovalStatusApproved, ApprovalStatusRejected:
		return true
	default:
		return false
	}
}

// OrganizerProfile maps to the `organizer_profiles` table in migration 000001_initial_schema.
type OrganizerProfile struct {
	ID                 uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID             uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex"`
	OrganizationName   string         `gorm:"type:varchar(200);not null"`
	OrganizationType   *string        `gorm:"type:varchar(100)"`
	RegistrationNumber *string        `gorm:"type:varchar(100)"`
	ContactEmail       string         `gorm:"type:varchar(255);not null"`
	ContactPhone       string         `gorm:"type:varchar(30);not null"`
	Address            *string        `gorm:"type:text"`
	ApprovalStatus     ApprovalStatus `gorm:"type:varchar(30);not null;default:'PENDING'"`
	RejectionReason    *string        `gorm:"type:text"`
	ReviewedBy         *uuid.UUID     `gorm:"type:uuid"`
	ReviewedAt         *time.Time     `gorm:"type:timestamptz"`
	CreatedAt          time.Time      `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt          time.Time      `gorm:"type:timestamptz;not null;default:now()"`
}

func (OrganizerProfile) TableName() string {
	return "organizer_profiles"
}

// OrganizerDocument maps to the `organizer_documents` table in migration 000001_initial_schema.
// StorageKey is strictly excluded from JSON serialization.
type OrganizerDocument struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	OrganizerID  uuid.UUID `gorm:"type:uuid;not null"`
	DocumentType string    `gorm:"type:varchar(100);not null"`
	FileName     string    `gorm:"type:varchar(255);not null"`
	StorageKey   string    `gorm:"type:text;not null;uniqueIndex" json:"-"`
	MimeType     string    `gorm:"type:varchar(100);not null"`
	FileSize     int64     `gorm:"type:bigint;not null"`
	UploadedAt   time.Time `gorm:"type:timestamptz;not null;default:now()"`
}

func (OrganizerDocument) TableName() string {
	return "organizer_documents"
}

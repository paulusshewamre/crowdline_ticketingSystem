package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on this model.

type CommissionScopeType string

const (
	CommissionScopeGlobal    CommissionScopeType = "GLOBAL"
	CommissionScopeOrganizer CommissionScopeType = "ORGANIZER"
	CommissionScopeEvent     CommissionScopeType = "EVENT"
)

// CommissionRule maps to the `commission_rules` table in migration 000001_initial_schema.
type CommissionRule struct {
	ID          uuid.UUID           `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ScopeType   CommissionScopeType `gorm:"type:varchar(20);not null" json:"scope_type"`
	OrganizerID *uuid.UUID          `gorm:"type:uuid" json:"organizer_id,omitempty"`
	EventID     *uuid.UUID          `gorm:"type:uuid" json:"event_id,omitempty"`
	Rate        string              `gorm:"type:numeric(5,2);not null" json:"rate"`
	IsActive    bool                `gorm:"not null;default:true" json:"is_active"`
	CreatedBy   *uuid.UUID          `gorm:"type:uuid" json:"created_by,omitempty"`
	CreatedAt   time.Time           `gorm:"type:timestamptz;not null;default:now()" json:"created_at"`
	UpdatedAt   time.Time           `gorm:"type:timestamptz;not null;default:now()" json:"updated_at"`
}

func (CommissionRule) TableName() string {
	return "commission_rules"
}

// CommissionRecord maps to the `commission_records` table in migration 000001_initial_schema.
type CommissionRecord struct {
	ID                 uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID            uuid.UUID `gorm:"type:uuid;not null;uniqueIndex" json:"order_id"`
	CommissionRuleID   uuid.UUID `gorm:"type:uuid;not null" json:"commission_rule_id"`
	GrossAmount        string    `gorm:"type:numeric(12,2);not null" json:"gross_amount"`
	Currency           string    `gorm:"type:text;not null" json:"currency"`
	CommissionRate     string    `gorm:"type:numeric(5,2);not null" json:"commission_rate"`
	CommissionAmount   string    `gorm:"type:numeric(12,2);not null" json:"commission_amount"`
	OrganizerNetAmount string    `gorm:"type:numeric(12,2);not null" json:"organizer_net_amount"`
	CreatedAt          time.Time `gorm:"type:timestamptz;not null;default:now()" json:"created_at"`
}

func (CommissionRecord) TableName() string {
	return "commission_records"
}

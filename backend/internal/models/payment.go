package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on this model.

const PaymentProviderSkyPay = "SKYPAY"

type PaymentStatus string

const (
	PaymentStatusInitiating        PaymentStatus = "INITIATING"
	PaymentStatusPending           PaymentStatus = "PENDING"
	PaymentStatusInitiationUnknown PaymentStatus = "INITIATION_UNKNOWN"
	PaymentStatusSuccess           PaymentStatus = "SUCCESS"
	PaymentStatusFailed            PaymentStatus = "FAILED"
	PaymentStatusCancelled         PaymentStatus = "CANCELLED"
)

func (s PaymentStatus) IsValid() bool {
	switch s {
	case PaymentStatusInitiating,
		PaymentStatusPending,
		PaymentStatusInitiationUnknown,
		PaymentStatusSuccess,
		PaymentStatusFailed,
		PaymentStatusCancelled:
		return true
	default:
		return false
	}
}

// Payment maps to the `payments` table in migration 000001_initial_schema.
type Payment struct {
	ID                 uuid.UUID        `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID            uuid.UUID        `gorm:"type:uuid;not null" json:"order_id"`
	Provider           string           `gorm:"type:varchar(50);not null;default:'SKYPAY'" json:"provider"`
	PaymentReference   string           `gorm:"type:varchar(100);not null;uniqueIndex" json:"payment_reference"`
	ProviderReference  *string          `gorm:"type:varchar(150)" json:"provider_reference,omitempty"`
	IdempotencyKey     string           `gorm:"type:varchar(150);not null" json:"idempotency_key"`
	Amount             string           `gorm:"type:numeric(12,2);not null" json:"amount"`
	Currency           string           `gorm:"type:text;not null" json:"currency"`
	Status             PaymentStatus    `gorm:"type:varchar(30);not null;default:'INITIATING'" json:"status"`
	FailureReason      *string          `gorm:"type:text" json:"failure_reason,omitempty"`
	RawProviderPayload *json.RawMessage `gorm:"type:jsonb" json:"-"`
	VerifiedAt         *time.Time       `gorm:"type:timestamptz" json:"verified_at,omitempty"`
	CreatedAt          time.Time        `gorm:"type:timestamptz;not null;default:now()" json:"created_at"`
	UpdatedAt          time.Time        `gorm:"type:timestamptz;not null;default:now()" json:"updated_at"`
}

func (Payment) TableName() string {
	return "payments"
}

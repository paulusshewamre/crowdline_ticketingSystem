package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on this model.

type TicketStatus string

const (
	TicketStatusValid     TicketStatus = "VALID"
	TicketStatusUsed      TicketStatus = "USED"
	TicketStatusCancelled TicketStatus = "CANCELLED"
	TicketStatusSuspended TicketStatus = "SUSPENDED"
)

// Ticket maps to the `tickets` table in migration 000001_initial_schema.
type Ticket struct {
	ID             uuid.UUID    `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	TicketNumber   string       `gorm:"type:varchar(100);not null;uniqueIndex" json:"ticket_number"`
	OrderItemID    uuid.UUID    `gorm:"type:uuid;not null" json:"order_item_id"`
	TicketSequence int          `gorm:"not null" json:"ticket_sequence"`
	QRPayload      string       `gorm:"type:text;not null;uniqueIndex" json:"qr_payload"`
	QRTokenHash    string       `gorm:"type:text;not null;uniqueIndex" json:"-"`
	Status         TicketStatus `gorm:"type:varchar(30);not null;default:'VALID'" json:"status"`
	IssuedAt       time.Time    `gorm:"type:timestamptz;not null;default:now()" json:"issued_at"`
	CheckedInAt    *time.Time   `gorm:"type:timestamptz" json:"checked_in_at,omitempty"`
}

func (Ticket) TableName() string {
	return "tickets"
}

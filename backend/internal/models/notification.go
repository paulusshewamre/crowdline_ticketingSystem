package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on this model.

const (
	NotificationTypeOrganizerApproved       = "ORGANIZER_APPROVED"
	NotificationTypeOrganizerRejected       = "ORGANIZER_REJECTED"
	NotificationTypeEventApproved           = "EVENT_APPROVED"
	NotificationTypeEventRejected           = "EVENT_REJECTED"
	NotificationTypeEventChangesRequired    = "EVENT_CHANGES_REQUESTED"
	NotificationTypeEventSuspended          = "EVENT_SUSPENDED"
	NotificationTypeEventUnsuspended        = "EVENT_UNSUSPENDED"
	NotificationTypeTicketPurchaseConfirmed = "TICKET_PURCHASE_CONFIRMED"
	NotificationTypeNewTicketSale           = "NEW_TICKET_SALE"
	NotificationTypeOrderRefundRequired     = "ORDER_REFUND_REQUIRED"
	NotificationTypeOrderRefunded           = "ORDER_REFUNDED"
)

// Notification maps to the `notifications` table in migration 000001_initial_schema.
type Notification struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID    uuid.UUID `gorm:"type:uuid;not null"`
	Title     string    `gorm:"type:varchar(200);not null"`
	Message   string    `gorm:"type:text;not null"`
	Type      string    `gorm:"type:varchar(50);not null"`
	IsRead    bool      `gorm:"not null;default:false"`
	CreatedAt time.Time `gorm:"type:timestamptz;not null;default:now()"`
}

func (Notification) TableName() string {
	return "notifications"
}

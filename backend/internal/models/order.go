package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on this model.

type OrderStatus string

const (
	OrderStatusPending        OrderStatus = "PENDING"
	OrderStatusConfirmed      OrderStatus = "CONFIRMED"
	OrderStatusFailed         OrderStatus = "FAILED"
	OrderStatusCancelled      OrderStatus = "CANCELLED"
	OrderStatusExpired        OrderStatus = "EXPIRED"
	OrderStatusRefundRequired OrderStatus = "REFUND_REQUIRED"
	OrderStatusRefunded       OrderStatus = "REFUNDED"
)

// Order maps to the `orders` table in migration 000001_initial_schema.
type Order struct {
	ID            uuid.UUID   `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderNumber   string      `gorm:"type:varchar(50);not null;uniqueIndex" json:"order_number"`
	CustomerID    uuid.UUID   `gorm:"type:uuid;not null" json:"customer_id"`
	EventID       uuid.UUID   `gorm:"type:uuid;not null" json:"event_id"`
	ReservationID uuid.UUID   `gorm:"type:uuid;not null;uniqueIndex" json:"reservation_id"`
	TotalAmount   string      `gorm:"type:numeric(12,2);not null" json:"total_amount"`
	Currency      string      `gorm:"type:text;not null" json:"currency"`
	Status        OrderStatus `gorm:"type:varchar(30);not null;default:'PENDING'" json:"status"`
	CreatedAt     time.Time   `gorm:"type:timestamptz;not null;default:now()" json:"created_at"`
	UpdatedAt     time.Time   `gorm:"type:timestamptz;not null;default:now()" json:"updated_at"`

	Items []OrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
}

func (Order) TableName() string {
	return "orders"
}

// OrderItem maps to the `order_items` table in migration 000001_initial_schema.
type OrderItem struct {
	ID               uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID          uuid.UUID `gorm:"type:uuid;not null" json:"order_id"`
	TicketCategoryID uuid.UUID `gorm:"type:uuid;not null" json:"ticket_category_id"`
	Quantity         int       `gorm:"not null" json:"quantity"`
	UnitPrice        string    `gorm:"type:numeric(12,2);not null" json:"unit_price"`
	LineTotal        string    `gorm:"type:numeric(12,2);not null" json:"line_total"`

	TicketCategory *TicketCategory `gorm:"foreignKey:TicketCategoryID" json:"-"`
}

func (OrderItem) TableName() string {
	return "order_items"
}

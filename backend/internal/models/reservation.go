package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on these models.

type ReservationStatus string

const (
	ReservationStatusActive    ReservationStatus = "ACTIVE"
	ReservationStatusConfirmed ReservationStatus = "CONFIRMED"
	ReservationStatusExpired   ReservationStatus = "EXPIRED"
	ReservationStatusCancelled ReservationStatus = "CANCELLED"
)

func (s ReservationStatus) IsValid() bool {
	switch s {
	case ReservationStatusActive,
		ReservationStatusConfirmed,
		ReservationStatusExpired,
		ReservationStatusCancelled:
		return true
	default:
		return false
	}
}

type Reservation struct {
	ID         uuid.UUID         `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	CustomerID uuid.UUID         `gorm:"type:uuid;not null"`
	EventID    uuid.UUID         `gorm:"type:uuid;not null"`
	Status     ReservationStatus `gorm:"type:varchar(30);not null;default:'ACTIVE'"`
	ExpiresAt  time.Time         `gorm:"type:timestamptz;not null"`
	CreatedAt  time.Time         `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt  time.Time         `gorm:"type:timestamptz;not null;default:now()"`

	Event *Event            `gorm:"foreignKey:EventID"`
	Items []ReservationItem `gorm:"foreignKey:ReservationID"`
}

func (Reservation) TableName() string {
	return "reservations"
}

type ReservationItem struct {
	ID               uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	ReservationID    uuid.UUID `gorm:"type:uuid;not null"`
	TicketCategoryID uuid.UUID `gorm:"type:uuid;not null"`
	Quantity         int       `gorm:"type:integer;not null"`
	UnitPrice        string    `gorm:"type:numeric(12,2);not null"`

	TicketCategory *TicketCategory `gorm:"foreignKey:TicketCategoryID"`
}

func (ReservationItem) TableName() string {
	return "reservation_items"
}

package models

import (
	"time"

	"github.com/google/uuid"
)

// Schema is managed exclusively via golang-migrate (`backend/migrations/`).
// Never call gorm.AutoMigrate on these models.

type EventCategory string

const (
	EventCategoryConcert    EventCategory = "CONCERT"
	EventCategoryFestival   EventCategory = "FESTIVAL"
	EventCategoryExhibition EventCategory = "EXHIBITION"
	EventCategorySports     EventCategory = "SPORTS"
	EventCategoryConference EventCategory = "CONFERENCE"
	EventCategoryOther      EventCategory = "OTHER"
)

func (c EventCategory) IsValid() bool {
	switch c {
	case EventCategoryConcert,
		EventCategoryFestival,
		EventCategoryExhibition,
		EventCategorySports,
		EventCategoryConference,
		EventCategoryOther:
		return true
	default:
		return false
	}
}

type EventStatus string

const (
	EventStatusDraft            EventStatus = "DRAFT"
	EventStatusPendingReview    EventStatus = "PENDING_REVIEW"
	EventStatusChangesRequested EventStatus = "CHANGES_REQUESTED"
	EventStatusApproved         EventStatus = "APPROVED"
	EventStatusRejected         EventStatus = "REJECTED"
	EventStatusSuspended        EventStatus = "SUSPENDED"
)

func (s EventStatus) IsValid() bool {
	switch s {
	case EventStatusDraft,
		EventStatusPendingReview,
		EventStatusChangesRequested,
		EventStatusApproved,
		EventStatusRejected,
		EventStatusSuspended:
		return true
	default:
		return false
	}
}

// Event maps to the `events` table in migration 000001_initial_schema.
type Event struct {
	ID               uuid.UUID     `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	OrganizerID      uuid.UUID     `gorm:"type:uuid;not null"`
	Name             string        `gorm:"type:varchar(200);not null"`
	Category         EventCategory `gorm:"type:varchar(50);not null"`
	Description      string        `gorm:"type:text;not null"`
	StartDate        time.Time     `gorm:"type:timestamptz;not null"`
	EndDate          *time.Time    `gorm:"type:timestamptz"`
	Location         string        `gorm:"type:text;not null"`
	Capacity         int           `gorm:"not null"`
	Status           EventStatus   `gorm:"type:varchar(30);not null;default:'DRAFT'"`
	ReviewComments   *string       `gorm:"type:text"`
	ReviewedBy       *uuid.UUID    `gorm:"type:uuid"`
	ReviewedAt       *time.Time    `gorm:"type:timestamptz"`
	PublishedAt      *time.Time    `gorm:"type:timestamptz"`
	SuspendedBy      *uuid.UUID    `gorm:"type:uuid"`
	SuspendedAt      *time.Time    `gorm:"type:timestamptz"`
	SuspensionReason *string       `gorm:"type:text"`
	CreatedAt        time.Time     `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt        time.Time     `gorm:"type:timestamptz;not null;default:now()"`
}

func (Event) TableName() string {
	return "events"
}

// EventDocument maps to the `event_documents` table in migration 000001_initial_schema.
type EventDocument struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	EventID      uuid.UUID `gorm:"type:uuid;not null"`
	DocumentType string    `gorm:"type:varchar(100);not null"`
	FileName     string    `gorm:"type:varchar(255);not null"`
	StorageKey   string    `gorm:"type:text;not null;unique" json:"-"`
	MimeType     string    `gorm:"type:varchar(100);not null"`
	FileSize     int64     `gorm:"not null"`
	UploadedAt   time.Time `gorm:"type:timestamptz;not null;default:now()"`
}

func (EventDocument) TableName() string {
	return "event_documents"
}

// EventImage maps to the `event_images` table in migration 000001_initial_schema.
type EventImage struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	EventID    uuid.UUID `gorm:"type:uuid;not null"`
	FileName   string    `gorm:"type:varchar(255);not null"`
	StorageKey string    `gorm:"type:text;not null;unique" json:"-"`
	MimeType   string    `gorm:"type:varchar(100);not null"`
	FileSize   int64     `gorm:"not null"`
	IsPrimary  bool      `gorm:"not null;default:false"`
	UploadedAt time.Time `gorm:"type:timestamptz;not null;default:now()"`
}

func (EventImage) TableName() string {
	return "event_images"
}

// TicketCategory maps to the `ticket_categories` table in migration 000001_initial_schema.
type TicketCategory struct {
	ID               uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	EventID          uuid.UUID `gorm:"type:uuid;not null"`
	Name             string    `gorm:"type:varchar(100);not null"`
	Description      string    `gorm:"type:text;not null"`
	Price            string    `gorm:"type:numeric(12,2);not null"`
	Currency         string    `gorm:"type:text;not null"`
	TotalQuantity    int       `gorm:"not null"`
	SoldQuantity     int       `gorm:"not null;default:0"`
	ReservedQuantity int       `gorm:"not null;default:0"`
	IsActive         bool      `gorm:"not null;default:true"`
	CreatedAt        time.Time `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt        time.Time `gorm:"type:timestamptz;not null;default:now()"`
}

func (TicketCategory) TableName() string {
	return "ticket_categories"
}

// AvailableQuantity computes remaining purchasable inventory (total - sold - reserved).
func (tc *TicketCategory) AvailableQuantity() int {
	if tc == nil {
		return 0
	}
	avail := tc.TotalQuantity - tc.SoldQuantity - tc.ReservedQuantity
	if avail < 0 {
		return 0
	}
	return avail
}

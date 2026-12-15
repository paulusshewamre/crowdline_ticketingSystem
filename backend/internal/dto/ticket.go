package dto

import (
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

type TicketResponse struct {
	ID               uuid.UUID           `json:"id"`
	TicketNumber     string              `json:"ticket_number"`
	OrderID          uuid.UUID           `json:"order_id"`
	OrderNumber      string              `json:"order_number"`
	OrderStatus      models.OrderStatus  `json:"order_status"`
	EventID          uuid.UUID           `json:"event_id"`
	EventName        string              `json:"event_name"`
	EventStartDate   time.Time           `json:"event_start_date"`
	EventEndDate     *time.Time          `json:"event_end_date,omitempty"`
	EventLocation    string              `json:"event_location"`
	TicketCategoryID uuid.UUID           `json:"ticket_category_id"`
	TicketCategory   string              `json:"ticket_category"`
	TicketSequence   int                 `json:"ticket_sequence"`
	UnitPrice        string              `json:"unit_price"`
	Currency         string              `json:"currency"`
	QRPayload        string              `json:"qr_payload"`
	Status           models.TicketStatus `json:"status"`
	IssuedAt         time.Time           `json:"issued_at"`
	CheckedInAt      *time.Time          `json:"checked_in_at,omitempty"`
}

type TicketListQuery struct {
	EventID string `form:"event_id"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

type VerifyTicketRequest struct {
	QRPayload    string `json:"qr_payload"`
	TicketNumber string `json:"ticket_number"`
}

type VerifyTicketResponse struct {
	Ticket    TicketResponse `json:"ticket"`
	CheckedIn bool           `json:"checked_in"`
}

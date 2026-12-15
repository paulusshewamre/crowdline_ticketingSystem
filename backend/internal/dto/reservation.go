package dto

import (
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

// CreateReservationItemRequest represents one ticket category and quantity in POST /api/v1/reservations (§15.4).
type CreateReservationItemRequest struct {
	TicketCategoryID string `json:"ticket_category_id" binding:"required,uuid"`
	Quantity         int    `json:"quantity" binding:"required,min=1,max=1000000"`
}

// CreateReservationRequest represents the request payload for POST /api/v1/reservations (§15.4).
type CreateReservationRequest struct {
	EventID string                         `json:"event_id" binding:"required,uuid"`
	Items   []CreateReservationItemRequest `json:"items" binding:"required,min=1,max=20,dive"`
}

// ReservationItemResponse represents a snapshotted line item in ReservationResponse.
type ReservationItemResponse struct {
	ID                 uuid.UUID `json:"id"`
	TicketCategoryID   uuid.UUID `json:"ticket_category_id"`
	TicketCategoryName string    `json:"ticket_category_name"`
	Quantity           int       `json:"quantity"`
	UnitPrice          string    `json:"unit_price"`
	LineTotal          string    `json:"line_total"`
}

// ReservationResponse represents a customer ticket hold returned by /api/v1/reservations endpoints (§15.4, §15.6).
type ReservationResponse struct {
	ID             uuid.UUID                 `json:"id"`
	CustomerID     uuid.UUID                 `json:"customer_id"`
	EventID        uuid.UUID                 `json:"event_id"`
	EventName      string                    `json:"event_name"`
	EventStartDate time.Time                 `json:"event_start_date"`
	EventLocation  string                    `json:"event_location"`
	Status         models.ReservationStatus  `json:"status"`
	IsExpired      bool                      `json:"is_expired"`
	Currency       string                    `json:"currency"`
	TotalAmount    string                    `json:"total_amount"`
	ExpiresAt      time.Time                 `json:"expires_at"`
	CreatedAt      time.Time                 `json:"created_at"`
	Items          []ReservationItemResponse `json:"items"`
}

// ToReservationResponse converts a Reservation model, its parent Event, and category display names
// into a ReservationResponse using exact integer-cent arithmetic (never float64).
func ToReservationResponse(
	res *models.Reservation,
	event *models.Event,
	categoryNames map[uuid.UUID]string,
	currency string,
	now time.Time,
) (*ReservationResponse, error) {
	if res == nil {
		return nil, fmt.Errorf("reservation is nil")
	}

	resolvedEvent := event
	if resolvedEvent == nil {
		resolvedEvent = res.Event
	}
	if resolvedEvent == nil {
		return nil, fmt.Errorf("event details are required for reservation response")
	}

	if len(res.Items) == 0 {
		return nil, fmt.Errorf("reservation must contain at least one item")
	}

	items := make([]ReservationItemResponse, 0, len(res.Items))
	var totalCents int64

	for _, item := range res.Items {
		if item.Quantity <= 0 {
			return nil, fmt.Errorf("reservation item quantity must be positive")
		}
		unitDec, err := ParseDecimalAmount(item.UnitPrice)
		if err != nil {
			return nil, fmt.Errorf("parse unit price for category %s: %w", item.TicketCategoryID, err)
		}
		if unitDec.Cents < 0 {
			return nil, fmt.Errorf("unit price cannot be negative")
		}

		qty := int64(item.Quantity)
		if unitDec.Cents > 0 && qty > math.MaxInt64/unitDec.Cents {
			return nil, fmt.Errorf("line total integer overflow")
		}
		lineCents := unitDec.Cents * qty
		if lineCents > MaxNumeric12_2Cents {
			return nil, fmt.Errorf("line total exceeds NUMERIC(12,2) limit")
		}
		if totalCents > MaxNumeric12_2Cents-lineCents {
			return nil, fmt.Errorf("reservation total exceeds NUMERIC(12,2) limit")
		}
		totalCents += lineCents

		catName := categoryNames[item.TicketCategoryID]
		if catName == "" && item.TicketCategory != nil {
			catName = item.TicketCategory.Name
		}

		items = append(items, ReservationItemResponse{
			ID:                 item.ID,
			TicketCategoryID:   item.TicketCategoryID,
			TicketCategoryName: catName,
			Quantity:           item.Quantity,
			UnitPrice:          unitDec.String(),
			LineTotal:          DecimalAmount{Cents: lineCents}.String(),
		})
	}

	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	expiresAt := res.ExpiresAt.UTC()
	isExpired := res.Status == models.ReservationStatusExpired ||
		(res.Status == models.ReservationStatusActive && !expiresAt.After(now))

	return &ReservationResponse{
		ID:             res.ID,
		CustomerID:     res.CustomerID,
		EventID:        res.EventID,
		EventName:      resolvedEvent.Name,
		EventStartDate: resolvedEvent.StartDate.UTC(),
		EventLocation:  resolvedEvent.Location,
		Status:         res.Status,
		IsExpired:      isExpired,
		Currency:       currency,
		TotalAmount:    DecimalAmount{Cents: totalCents}.String(),
		ExpiresAt:      expiresAt,
		CreatedAt:      res.CreatedAt.UTC(),
		Items:          items,
	}, nil
}

package dto

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

func TestToReservationResponseExactMinorUnitMathAndFallbacks(t *testing.T) {
	t.Parallel()

	resID := uuid.New()
	custID := uuid.New()
	eventID := uuid.New()
	catVIP := uuid.New()
	catNormal := uuid.New()
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)

	ev := &models.Event{
		ID:        eventID,
		Name:      "Ethio Symphony Night",
		StartDate: now.Add(48 * time.Hour),
		Location:  "National Theatre, Addis Ababa",
	}

	res := &models.Reservation{
		ID:         resID,
		CustomerID: custID,
		EventID:    eventID,
		Status:     models.ReservationStatusActive,
		ExpiresAt:  now.Add(10 * time.Minute),
		CreatedAt:  now,
		Event:      ev,
		Items: []models.ReservationItem{
			{
				ID:               uuid.New(),
				ReservationID:    resID,
				TicketCategoryID: catVIP,
				Quantity:         3,
				UnitPrice:        "19.99",
			},
			{
				ID:               uuid.New(),
				ReservationID:    resID,
				TicketCategoryID: catNormal,
				Quantity:         2,
				UnitPrice:        "750.00",
				TicketCategory: &models.TicketCategory{
					ID:   catNormal,
					Name: "Normal Fallback",
				},
			},
		},
	}

	out, err := ToReservationResponse(res, nil, nil, "ETB", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if out.IsExpired {
		t.Fatalf("expected active hold with future expires_at to have IsExpired=false")
	}
	if out.EventName != "Ethio Symphony Night" || out.EventLocation != "National Theatre, Addis Ababa" {
		t.Fatalf("expected event details from res.Event fallback, got %+v", out)
	}
	if !out.EventStartDate.Equal(ev.StartDate.UTC()) {
		t.Fatalf("expected event_start_date %v, got %v", ev.StartDate.UTC(), out.EventStartDate)
	}
	if out.TotalAmount != "1559.97" {
		t.Fatalf("expected exact total_amount 1559.97, got %s", out.TotalAmount)
	}
	if out.Items[0].LineTotal != "59.97" || out.Items[0].TicketCategoryName != "" {
		t.Fatalf("unexpected first item: %+v", out.Items[0])
	}
	if out.Items[1].LineTotal != "1500.00" || out.Items[1].TicketCategoryName != "Normal Fallback" {
		t.Fatalf("unexpected second item: %+v", out.Items[1])
	}

	pastOut, err := ToReservationResponse(res, ev, nil, "ETB", now.Add(11*time.Minute))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !pastOut.IsExpired || pastOut.Status != models.ReservationStatusActive {
		t.Fatalf("expected past-due ACTIVE hold to report IsExpired=true while preserving DB status ACTIVE, got %+v", pastOut)
	}
}

func TestToReservationResponseValidationAndOverflowCases(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	ev := &models.Event{
		ID:        uuid.New(),
		Name:      "Valid Event",
		StartDate: now.Add(24 * time.Hour),
		Location:  "Addis Ababa",
	}

	cases := []struct {
		name  string
		res   *models.Reservation
		event *models.Event
	}{
		{name: "nil reservation", res: nil, event: ev},
		{
			name: "missing event on both parameter and res.Event",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 1, UnitPrice: "100.00"}},
			},
			event: nil,
		},
		{
			name: "empty items slice",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now, Items: nil,
			},
			event: ev,
		},
		{
			name: "zero quantity",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 0, UnitPrice: "100.00"}},
			},
			event: ev,
		},
		{
			name: "negative quantity",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: -1, UnitPrice: "100.00"}},
			},
			event: ev,
		},
		{
			name: "invalid decimal price",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 1, UnitPrice: "not-a-price"}},
			},
			event: ev,
		},
		{
			name: "negative unit price",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 1, UnitPrice: "-50.00"}},
			},
			event: ev,
		},
		{
			name: "single-line overflow exceeds NUMERIC(12,2)",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 2, UnitPrice: "9999999999.99"}},
			},
			event: ev,
		},
		{
			name: "multi-line cumulative total overflow across individually valid lines",
			res: &models.Reservation{
				ID: uuid.New(), EventID: ev.ID, Status: models.ReservationStatusActive,
				ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now,
				Items: []models.ReservationItem{
					{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 1, UnitPrice: "6000000000.00"},
					{ID: uuid.New(), TicketCategoryID: uuid.New(), Quantity: 1, UnitPrice: "5000000000.00"},
				},
			},
			event: ev,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ToReservationResponse(tc.res, tc.event, nil, "ETB", now); err == nil {
				t.Fatalf("expected error for case %q, got nil", tc.name)
			}
		})
	}
}

func TestCreateReservationRequestUUIDBindingValidation(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/reservations", func(c *gin.Context) {
		var req CreateReservationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusOK)
	})

	badPayloads := []string{
		`{"event_id":"not-a-uuid","items":[{"ticket_category_id":"11111111-1111-1111-1111-111111111111","quantity":1}]}`,
		`{"event_id":"11111111-1111-1111-1111-111111111111","items":[{"ticket_category_id":"bad-cat-uuid","quantity":1}]}`,
	}

	for _, body := range badPayloads {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/reservations", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid UUID payload %s, got %d", body, w.Code)
		}
	}

	validBody := `{"event_id":"11111111-1111-1111-1111-111111111111","items":[{"ticket_category_id":"22222222-2222-2222-2222-222222222222","quantity":2}]}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/reservations", bytes.NewBufferString(validBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid UUID payload, got %d (%s)", w.Code, w.Body.String())
	}
}

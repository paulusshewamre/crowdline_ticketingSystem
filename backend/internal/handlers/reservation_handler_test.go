package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
)

type stubReservationService struct {
	createFn func(ctx context.Context, customerID uuid.UUID, req dto.CreateReservationRequest, ipAddress *string) (*dto.ReservationResponse, error)
	getFn    func(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID) (*dto.ReservationResponse, error)
	cancelFn func(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID, ipAddress *string) error
}

func (s *stubReservationService) CreateReservation(ctx context.Context, customerID uuid.UUID, req dto.CreateReservationRequest, ipAddress *string) (*dto.ReservationResponse, error) {
	return s.createFn(ctx, customerID, req, ipAddress)
}

func (s *stubReservationService) GetReservation(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID) (*dto.ReservationResponse, error) {
	return s.getFn(ctx, customerID, reservationID)
}

func (s *stubReservationService) CancelReservation(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID, ipAddress *string) error {
	return s.cancelFn(ctx, customerID, reservationID, ipAddress)
}

func TestReservationHandlerEndpoints(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	customerID := uuid.New()
	resID := uuid.New()
	eventID := uuid.New()
	catID := uuid.New()
	now := time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC)

	sampleResp := &dto.ReservationResponse{
		ID:             resID,
		CustomerID:     customerID,
		EventID:        eventID,
		EventName:      "Ethio Jazz Gala",
		EventStartDate: now.Add(48 * time.Hour),
		EventLocation:  "Millennium Hall",
		Status:         models.ReservationStatusActive,
		IsExpired:      false,
		Currency:       "ETB",
		TotalAmount:    "1500.00",
		ExpiresAt:      now.Add(10 * time.Minute),
		CreatedAt:      now,
		Items: []dto.ReservationItemResponse{
			{
				ID:                 uuid.New(),
				TicketCategoryID:   catID,
				TicketCategoryName: "VIP",
				Quantity:           2,
				UnitPrice:          "750.00",
				LineTotal:          "1500.00",
			},
		},
	}

	svc := &stubReservationService{
		createFn: func(_ context.Context, cid uuid.UUID, req dto.CreateReservationRequest, _ *string) (*dto.ReservationResponse, error) {
			require.Equal(t, customerID, cid)
			require.Equal(t, eventID.String(), req.EventID)
			return sampleResp, nil
		},
		getFn: func(_ context.Context, cid uuid.UUID, rid uuid.UUID) (*dto.ReservationResponse, error) {
			if cid != customerID {
				return nil, domain.ErrForbidden
			}
			if rid != resID {
				return nil, domain.ErrNotFound
			}
			return sampleResp, nil
		},
		cancelFn: func(_ context.Context, cid uuid.UUID, rid uuid.UUID, _ *string) error {
			if rid != resID {
				return domain.ErrInvalidStateTransition
			}
			require.Equal(t, customerID, cid)
			return nil
		},
	}

	h := NewReservationHandler(svc)

	newTestEngine := func(withAuth bool) *gin.Engine {
		r := gin.New()
		if withAuth {
			r.Use(func(c *gin.Context) {
				c.Set("auth_user_id", customerID)
				c.Next()
			})
		}
		r.POST("/api/v1/reservations", h.CreateReservation)
		r.GET("/api/v1/reservations/:id", h.GetReservation)
		r.DELETE("/api/v1/reservations/:id", h.CancelReservation)
		return r
	}

	// 1. POST /api/v1/reservations -> 201 Created
	r := newTestEngine(true)
	body := `{"event_id":"` + eventID.String() + `","items":[{"ticket_category_id":"` + catID.String() + `","quantity":2}]}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var env dto.SuccessResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))

	// 2. POST with invalid UUID -> 400 VALIDATION_ERROR
	wBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(`{"event_id":"not-uuid","items":[]}`))
	reqBad.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(wBad, reqBad)
	require.Equal(t, http.StatusBadRequest, wBad.Code)

	// 3. GET /api/v1/reservations/:id -> 200 OK & invalid UUID -> 400 INVALID_RESERVATION_ID
	wGet := httptest.NewRecorder()
	r.ServeHTTP(wGet, httptest.NewRequest(http.MethodGet, "/api/v1/reservations/"+resID.String(), nil))
	require.Equal(t, http.StatusOK, wGet.Code)

	wGetBad := httptest.NewRecorder()
	r.ServeHTTP(wGetBad, httptest.NewRequest(http.MethodGet, "/api/v1/reservations/bad-id", nil))
	require.Equal(t, http.StatusBadRequest, wGetBad.Code)

	// 4. DELETE /api/v1/reservations/:id -> 204 No Content & conflict -> 409
	wDel := httptest.NewRecorder()
	r.ServeHTTP(wDel, httptest.NewRequest(http.MethodDelete, "/api/v1/reservations/"+resID.String(), nil))
	require.Equal(t, http.StatusNoContent, wDel.Code)

	wDelConflict := httptest.NewRecorder()
	r.ServeHTTP(wDelConflict, httptest.NewRequest(http.MethodDelete, "/api/v1/reservations/"+uuid.New().String(), nil))
	require.Equal(t, http.StatusConflict, wDelConflict.Code)

	// 5. POST oversized body -> 413 PAYLOAD_TOO_LARGE
	wLarge := httptest.NewRecorder()
	reqLarge := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(body))
	reqLarge.Header.Set("Content-Type", "application/json")
	reqLarge.Body = http.MaxBytesReader(wLarge, reqLarge.Body, 10)
	r.ServeHTTP(wLarge, reqLarge)
	require.Equal(t, http.StatusRequestEntityTooLarge, wLarge.Code)

	// 6. Missing auth context -> 401 Unauthorized
	rUnauth := newTestEngine(false)
	wUnauth := httptest.NewRecorder()
	rUnauth.ServeHTTP(wUnauth, httptest.NewRequest(http.MethodGet, "/api/v1/reservations/"+resID.String(), nil))
	require.Equal(t, http.StatusUnauthorized, wUnauth.Code)
}

package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
)

// ReservationService defines customer ticket hold operations required by ReservationHandler (FR-08, FR-09).
type ReservationService interface {
	CreateReservation(ctx context.Context, customerID uuid.UUID, req dto.CreateReservationRequest, ipAddress *string) (*dto.ReservationResponse, error)
	GetReservation(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID) (*dto.ReservationResponse, error)
	CancelReservation(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID, ipAddress *string) error
}

// ReservationHandler exposes Phase 6 customer reservation HTTP endpoints (§15.4).
type ReservationHandler struct {
	reservationService ReservationService
}

// NewReservationHandler constructs a ReservationHandler.
func NewReservationHandler(reservationService ReservationService) *ReservationHandler {
	return &ReservationHandler{
		reservationService: reservationService,
	}
}

// CreateReservation godoc
// @Summary Create a temporary ticket reservation hold
// @Tags Reservations
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.CreateReservationRequest true "Reservation items"
// @Success 201 {object} dto.SuccessResponse{data=dto.ReservationResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Router /api/v1/reservations [post]
func (h *ReservationHandler) CreateReservation(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.CreateReservationRequest
	if !bindJSON(c, &req) {
		return
	}

	ip := clientIPPointer(c)
	created, err := h.reservationService.CreateReservation(c.Request.Context(), customerID, req, ip)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, created)
}

// GetReservation godoc
// @Summary Get an owned ticket reservation hold
// @Tags Reservations
// @Security BearerAuth
// @Produce json
// @Param id path string true "Reservation UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.ReservationResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/reservations/{id} [get]
func (h *ReservationHandler) GetReservation(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	reservationID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || reservationID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_RESERVATION_ID",
			"Reservation ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	res, err := h.reservationService.GetReservation(c.Request.Context(), customerID, reservationID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, res)
}

// CancelReservation godoc
// @Summary Cancel an owned active reservation hold and release inventory
// @Tags Reservations
// @Security BearerAuth
// @Produce json
// @Param id path string true "Reservation UUID"
// @Success 204 "No Content"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/reservations/{id} [delete]
func (h *ReservationHandler) CancelReservation(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	reservationID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || reservationID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_RESERVATION_ID",
			"Reservation ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	ip := clientIPPointer(c)
	if err := h.reservationService.CancelReservation(c.Request.Context(), customerID, reservationID, ip); err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func clientIPPointer(c *gin.Context) *string {
	raw := strings.TrimSpace(c.ClientIP())
	if raw == "" {
		return nil
	}
	return &raw
}

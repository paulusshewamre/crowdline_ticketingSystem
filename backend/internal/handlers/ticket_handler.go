package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

// TicketService defines customer ticket wallet, PDF pass download, and entrance QR check-in operations (FR-12, DEC-07, DEC-15).
type TicketService interface {
	ListMyTickets(ctx context.Context, customerID uuid.UUID, q dto.TicketListQuery) ([]dto.TicketResponse, int64, int, int, error)
	GetMyTicket(ctx context.Context, customerID, ticketID uuid.UUID) (*dto.TicketResponse, error)
	DownloadTicketPDF(ctx context.Context, customerID, ticketID uuid.UUID) ([]byte, string, error)
	VerifyAndCheckInTicket(ctx context.Context, actorID uuid.UUID, actorRole models.UserRole, eventID uuid.UUID, req dto.VerifyTicketRequest, ipAddress *string) (*dto.VerifyTicketResponse, error)
}

// TicketHandler exposes Phase 7 customer ticket and organizer entrance check-in HTTP endpoints (§15.4).
type TicketHandler struct {
	ticketService TicketService
}

// NewTicketHandler constructs a TicketHandler.
func NewTicketHandler(ticketService TicketService) *TicketHandler {
	return &TicketHandler{ticketService: ticketService}
}

// ListMyTickets godoc
// @Summary List purchased electronic tickets for the authenticated customer
// @Tags Tickets
// @Security BearerAuth
// @Produce json
// @Param event_id query string false "Filter by event UUID"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.TicketResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/my-tickets [get]
func (h *TicketHandler) ListMyTickets(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var q dto.TicketListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid ticket query parameters", nil)
		return
	}

	items, total, page, limit, err := h.ticketService.ListMyTickets(c.Request.Context(), customerID, q)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, buildHandlerPagination(page, limit, total))
}

// GetMyTicket godoc
// @Summary Get details and signed QR payload for an owned electronic ticket
// @Tags Tickets
// @Security BearerAuth
// @Produce json
// @Param id path string true "Ticket UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.TicketResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/my-tickets/{id} [get]
func (h *TicketHandler) GetMyTicket(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	ticketID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || ticketID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_TICKET_ID",
			"Ticket ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	ticket, err := h.ticketService.GetMyTicket(c.Request.Context(), customerID, ticketID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, ticket)
}

// DownloadTicketPDF godoc
// @Summary Download a printable PDF pass with embedded QR code for an owned ticket
// @Tags Tickets
// @Security BearerAuth
// @Produce application/pdf
// @Param id path string true "Ticket UUID"
// @Success 200 {file} file
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/my-tickets/{id}/download [get]
func (h *TicketHandler) DownloadTicketPDF(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	ticketID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || ticketID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_TICKET_ID",
			"Ticket ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	pdfBytes, filename, err := h.ticketService.DownloadTicketPDF(c.Request.Context(), customerID, ticketID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", buildAttachmentDisposition(filename))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private")
	c.Header("Pragma", "no-cache")
	c.Header("Content-Length", strconv.Itoa(len(pdfBytes)))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// VerifyAndCheckInTicket godoc
// @Summary Verify a ticket QR payload or ticket number and atomically check in at the event entrance
// @Tags Organizer Tickets
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.VerifyTicketRequest true "QR payload or ticket number"
// @Success 200 {object} dto.SuccessResponse{data=dto.VerifyTicketResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/organizer/events/{id}/tickets/verify [post]
func (h *TicketHandler) VerifyAndCheckInTicket(c *gin.Context) {
	actorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}
	actorRole, _ := middleware.GetAuthUserRole(c)

	eventID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || eventID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	var req dto.VerifyTicketRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := h.ticketService.VerifyAndCheckInTicket(
		c.Request.Context(),
		actorID,
		actorRole,
		eventID,
		req,
		clientIPPointer(c),
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, resp)
}

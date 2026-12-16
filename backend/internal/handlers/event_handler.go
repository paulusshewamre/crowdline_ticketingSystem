package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

// EventService defines the Phase 5 event management, ticket category, media/permit,
// admin moderation, and public discovery operations required by EventHandler.
type EventService interface {
	// Organizer event CRUD & submission
	CreateEvent(ctx context.Context, userID uuid.UUID, req dto.CreateEventRequest, ipAddress string) (dto.OrganizerEventResponse, error)
	ListOrganizerEvents(ctx context.Context, userID uuid.UUID, query dto.OrganizerEventsQuery) ([]dto.OrganizerEventResponse, dto.Pagination, error)
	GetOrganizerEvent(ctx context.Context, userID uuid.UUID, eventID uuid.UUID) (dto.OrganizerEventResponse, error)
	UpdateEvent(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, req dto.UpdateEventRequest, ipAddress string) (dto.OrganizerEventResponse, error)
	SubmitEventForReview(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, ipAddress string) (dto.OrganizerEventResponse, error)

	// Ticket categories
	CreateTicketCategory(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, req dto.CreateTicketCategoryRequest, ipAddress string) (dto.TicketCategoryResponse, error)
	UpdateTicketCategory(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, categoryID uuid.UUID, req dto.UpdateTicketCategoryRequest, ipAddress string) (dto.TicketCategoryResponse, error)
	DeleteTicketCategory(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, categoryID uuid.UUID, ipAddress string) error

	// Event legal documents & promotional images
	UploadEventDocument(
		ctx context.Context,
		userID uuid.UUID,
		eventID uuid.UUID,
		documentType string,
		fileName string,
		reader io.Reader,
		declaredSize int64,
		ipAddress string,
	) (dto.EventDocumentResponse, error)
	DownloadEventDocument(ctx context.Context, callerUserID uuid.UUID, callerRole models.UserRole, eventID uuid.UUID, docID uuid.UUID) (dto.DocumentDownloadResult, error)
	DeleteEventDocument(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, docID uuid.UUID, ipAddress string) error
	UploadEventImage(
		ctx context.Context,
		userID uuid.UUID,
		eventID uuid.UUID,
		fileName string,
		reader io.Reader,
		declaredSize int64,
		isPrimaryRequested bool,
		ipAddress string,
	) (dto.EventImageResponse, error)
	SetPrimaryEventImage(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, imageID uuid.UUID, ipAddress string) (dto.EventImageResponse, error)
	DeleteEventImage(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, imageID uuid.UUID, ipAddress string) error
	OpenEventImage(ctx context.Context, callerUserID uuid.UUID, callerRole models.UserRole, eventID uuid.UUID, imageID uuid.UUID) (dto.DocumentDownloadResult, error)

	// Admin moderation
	AdminListEvents(ctx context.Context, adminID uuid.UUID, query dto.AdminEventsQuery) ([]dto.AdminEventResponse, dto.Pagination, error)
	AdminGetEvent(ctx context.Context, adminID uuid.UUID, eventID uuid.UUID) (dto.AdminEventResponse, error)
	AdminApproveEvent(ctx context.Context, adminID uuid.UUID, eventID uuid.UUID, comments *string, ipAddress string) (dto.AdminEventResponse, error)
	AdminRequestEventChanges(ctx context.Context, adminID uuid.UUID, eventID uuid.UUID, comments string, ipAddress string) (dto.AdminEventResponse, error)
	AdminRejectEvent(ctx context.Context, adminID uuid.UUID, eventID uuid.UUID, reason string, ipAddress string) (dto.AdminEventResponse, error)
	AdminSuspendEvent(ctx context.Context, adminID uuid.UUID, eventID uuid.UUID, reason string, ipAddress string) (dto.AdminEventResponse, error)
	AdminUnsuspendEvent(ctx context.Context, adminID uuid.UUID, eventID uuid.UUID, comments *string, ipAddress string) (dto.AdminEventResponse, error)

	// Public discovery
	ListPublicEvents(ctx context.Context, query dto.PublicEventsQuery) ([]dto.PublicEventSummaryResponse, dto.Pagination, error)
	GetPublicEvent(ctx context.Context, eventID uuid.UUID) (dto.PublicEventDetailResponse, error)
	ListPublicEventTicketCategories(ctx context.Context, eventID uuid.UUID) ([]dto.TicketCategoryResponse, error)
}

// EventHandler exposes all Phase 5 HTTP endpoints (§15.3).
type EventHandler struct {
	eventService EventService
	storage      storage.StorageService
}

// NewEventHandler constructs an EventHandler.
func NewEventHandler(eventService EventService, storageSvc storage.StorageService) *EventHandler {
	return &EventHandler{
		eventService: eventService,
		storage:      storageSvc,
	}
}

// ListPublicEvents godoc
// @Summary Browse and filter approved public events
// @Tags Public Events
// @Produce json
// @Param q query string false "Search by event name, description, location, category, or organizer"
// @Param category query string false "Event category (CONCERT, FESTIVAL, EXHIBITION, SPORTS, CONFERENCE, OTHER)"
// @Param date_from query string false "Start date lower bound (YYYY-MM-DD or RFC3339)"
// @Param date_to query string false "Start date upper bound (YYYY-MM-DD or RFC3339)"
// @Param location query string false "Venue or city filter"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.PublicEventSummaryResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Router /api/v1/events [get]
func (h *EventHandler) ListPublicEvents(c *gin.Context) {
	var query dto.PublicEventsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid query parameters", nil)
		return
	}

	items, pagination, err := h.eventService.ListPublicEvents(c.Request.Context(), query)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, pagination)
}

// GetPublicEvent godoc
// @Summary Get approved public event details, gallery, and active ticket categories
// @Tags Public Events
// @Produce json
// @Param id path string true "Event UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.PublicEventDetailResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/events/{id} [get]
func (h *EventHandler) GetPublicEvent(c *gin.Context) {
	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	detail, err := h.eventService.GetPublicEvent(c.Request.Context(), eventID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, detail)
}

// ListPublicEventTicketCategories godoc
// @Summary List active ticket categories for an approved event
// @Tags Public Events
// @Produce json
// @Param id path string true "Event UUID"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.TicketCategoryResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/ticket-categories [get]
func (h *EventHandler) ListPublicEventTicketCategories(c *gin.Context) {
	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	cats, err := h.eventService.ListPublicEventTicketCategories(c.Request.Context(), eventID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, cats)
}

// GetEventImage godoc
// @Summary Stream a promotional event image (public for APPROVED events; owner/admin for unapproved)
// @Tags Public Events
// @Produce application/octet-stream
// @Param id path string true "Event UUID"
// @Param imgId path string true "Image UUID"
// @Success 200 {file} binary
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/images/{imgId} [get]
func (h *EventHandler) GetEventImage(c *gin.Context) {
	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	imageID, ok := parseEventUUIDParam(c, "imgId", "INVALID_IMAGE_ID", "Image ID must be a valid UUID")
	if !ok {
		return
	}

	callerID, _ := middleware.GetAuthUserID(c)
	callerRole, _ := middleware.GetAuthUserRole(c)

	meta, err := h.eventService.OpenEventImage(c.Request.Context(), callerID, callerRole, eventID, imageID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	h.streamInlineImage(c, meta)
}

// ListOrganizerEvents godoc
// @Summary List authenticated approved organizer's events
// @Tags Organizer Events
// @Security BearerAuth
// @Produce json
// @Param status query string false "Event status filter"
// @Param q query string false "Search by event name, location, or category"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.OrganizerEventResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/organizer/events [get]
func (h *EventHandler) ListOrganizerEvents(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var query dto.OrganizerEventsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid query parameters", nil)
		return
	}

	items, pagination, err := h.eventService.ListOrganizerEvents(c.Request.Context(), userID, query)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, pagination)
}

// GetOrganizerEvent godoc
// @Summary Get full organizer event details including ticket categories, images, and legal permits
// @Tags Organizer Events
// @Security BearerAuth
// @Produce json
// @Param id path string true "Event UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/organizer/events/{id} [get]
func (h *EventHandler) GetOrganizerEvent(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	detail, err := h.eventService.GetOrganizerEvent(c.Request.Context(), userID, eventID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, detail)
}

// CreateEvent godoc
// @Summary Create a new event in DRAFT status (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.CreateEventRequest true "Event creation payload"
// @Success 201 {object} dto.SuccessResponse{data=dto.OrganizerEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/events [post]
func (h *EventHandler) CreateEvent(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.CreateEventRequest
	if !bindJSON(c, &req) {
		return
	}

	created, err := h.eventService.CreateEvent(c.Request.Context(), userID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, created)
}

// UpdateEvent godoc
// @Summary Update an owned event's metadata (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.UpdateEventRequest true "Partial event update payload"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/events/{id} [patch]
func (h *EventHandler) UpdateEvent(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.UpdateEventRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.eventService.UpdateEvent(c.Request.Context(), userID, eventID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// SubmitEvent godoc
// @Summary Submit a DRAFT or CHANGES_REQUESTED event for admin review (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Produce json
// @Param id path string true "Event UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 422 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/submit [post]
func (h *EventHandler) SubmitEvent(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	submitted, err := h.eventService.SubmitEventForReview(c.Request.Context(), userID, eventID, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, submitted)
}

// UploadEventDocument godoc
// @Summary Upload a private legal permit document for an event (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Event UUID"
// @Param document_type formData string true "Legal permit category"
// @Param file formData file true "PDF, JPEG, or PNG document (max 10 MB)"
// @Success 201 {object} dto.SuccessResponse{data=dto.EventDocumentResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 413 {object} dto.ErrorResponse
// @Failure 415 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/documents [post]
func (h *EventHandler) UploadEventDocument(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, storage.MaxMultipartRequestBytes)

	if err := c.Request.ParseMultipartForm(storage.MaxMultipartRequestBytes); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			RespondDomainError(c, err)
			return
		}
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid multipart form payload", nil)
		return
	}
	if c.Request.MultipartForm != nil {
		defer func() {
			_ = c.Request.MultipartForm.RemoveAll()
		}()
	}

	documentType := strings.TrimSpace(c.PostForm("document_type"))
	if documentType == "" {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "document_type is required", map[string]string{"field": "document_type"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Document file is required", map[string]string{"field": "file"})
		return
	}

	src, err := fileHeader.Open()
	if err != nil {
		RespondInternalError(c)
		return
	}
	defer func() {
		_ = src.Close()
	}()

	doc, err := h.eventService.UploadEventDocument(
		c.Request.Context(),
		userID,
		eventID,
		documentType,
		fileHeader.Filename,
		src,
		fileHeader.Size,
		c.ClientIP(),
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, doc)
}

// DownloadEventDocument godoc
// @Summary Download a private event legal permit document (Owning Organizer or Admin only)
// @Tags Organizer Events
// @Security BearerAuth
// @Produce application/octet-stream
// @Param id path string true "Event UUID"
// @Param docId path string true "Document UUID"
// @Success 200 {file} binary
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/documents/{docId} [get]
func (h *EventHandler) DownloadEventDocument(c *gin.Context) {
	callerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}
	callerRole, ok := middleware.GetAuthUserRole(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	docID, ok := parseEventUUIDParam(c, "docId", "INVALID_DOCUMENT_ID", "Document ID must be a valid UUID")
	if !ok {
		return
	}

	meta, err := h.eventService.DownloadEventDocument(c.Request.Context(), callerID, callerRole, eventID, docID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	h.streamAttachmentDocument(c, meta)
}

// DeleteEventDocument godoc
// @Summary Delete an event legal document while DRAFT or CHANGES_REQUESTED (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Param id path string true "Event UUID"
// @Param docId path string true "Document UUID"
// @Success 204 "No Content"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/documents/{docId} [delete]
func (h *EventHandler) DeleteEventDocument(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	docID, ok := parseEventUUIDParam(c, "docId", "INVALID_DOCUMENT_ID", "Document ID must be a valid UUID")
	if !ok {
		return
	}

	if err := h.eventService.DeleteEventDocument(c.Request.Context(), userID, eventID, docID, c.ClientIP()); err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// UploadEventImage godoc
// @Summary Upload a promotional event image (max 5 per event, JPEG/PNG/WEBP <= 5 MB)
// @Tags Organizer Events
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Event UUID"
// @Param is_primary formData boolean false "Set uploaded image as primary cover"
// @Param file formData file true "JPEG, PNG, or WEBP image (max 5 MB)"
// @Success 201 {object} dto.SuccessResponse{data=dto.EventImageResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 413 {object} dto.ErrorResponse
// @Failure 415 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/images [post]
func (h *EventHandler) UploadEventImage(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, storage.MaxImageMultipartRequestBytes)

	if err := c.Request.ParseMultipartForm(storage.MaxImageMultipartRequestBytes); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			RespondDomainError(c, err)
			return
		}
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid multipart form payload", nil)
		return
	}
	if c.Request.MultipartForm != nil {
		defer func() {
			_ = c.Request.MultipartForm.RemoveAll()
		}()
	}

	isPrimary := false
	if rawPrimary := strings.TrimSpace(c.PostForm("is_primary")); rawPrimary != "" {
		parsedBool, parseErr := strconv.ParseBool(rawPrimary)
		if parseErr != nil {
			RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "is_primary must be true or false", map[string]string{"field": "is_primary"})
			return
		}
		isPrimary = parsedBool
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Image file is required", map[string]string{"field": "file"})
		return
	}

	src, err := fileHeader.Open()
	if err != nil {
		RespondInternalError(c)
		return
	}
	defer func() {
		_ = src.Close()
	}()

	img, err := h.eventService.UploadEventImage(
		c.Request.Context(),
		userID,
		eventID,
		fileHeader.Filename,
		src,
		fileHeader.Size,
		isPrimary,
		c.ClientIP(),
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, img)
}

// SetPrimaryEventImage godoc
// @Summary Designate an event image as the primary cover photo (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Produce json
// @Param id path string true "Event UUID"
// @Param imgId path string true "Image UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.EventImageResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/images/{imgId}/primary [patch]
func (h *EventHandler) SetPrimaryEventImage(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	imageID, ok := parseEventUUIDParam(c, "imgId", "INVALID_IMAGE_ID", "Image ID must be a valid UUID")
	if !ok {
		return
	}

	updated, err := h.eventService.SetPrimaryEventImage(c.Request.Context(), userID, eventID, imageID, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// DeleteEventImage godoc
// @Summary Delete a promotional event image (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Param id path string true "Event UUID"
// @Param imgId path string true "Image UUID"
// @Success 204 "No Content"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/images/{imgId} [delete]
func (h *EventHandler) DeleteEventImage(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	imageID, ok := parseEventUUIDParam(c, "imgId", "INVALID_IMAGE_ID", "Image ID must be a valid UUID")
	if !ok {
		return
	}

	if err := h.eventService.DeleteEventImage(c.Request.Context(), userID, eventID, imageID, c.ClientIP()); err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// CreateTicketCategory godoc
// @Summary Create a ticket category within event capacity bounds (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.CreateTicketCategoryRequest true "Ticket category payload"
// @Success 201 {object} dto.SuccessResponse{data=dto.TicketCategoryResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/ticket-categories [post]
func (h *EventHandler) CreateTicketCategory(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.CreateTicketCategoryRequest
	if !bindJSON(c, &req) {
		return
	}

	created, err := h.eventService.CreateTicketCategory(c.Request.Context(), userID, eventID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, created)
}

// UpdateTicketCategory godoc
// @Summary Update a ticket category or soft-deactivate it (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param catId path string true "Ticket Category UUID"
// @Param request body dto.UpdateTicketCategoryRequest true "Partial ticket category update payload"
// @Success 200 {object} dto.SuccessResponse{data=dto.TicketCategoryResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 422 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/ticket-categories/{catId} [patch]
func (h *EventHandler) UpdateTicketCategory(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	categoryID, ok := parseEventUUIDParam(c, "catId", "INVALID_CATEGORY_ID", "Ticket category ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.UpdateTicketCategoryRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.eventService.UpdateTicketCategory(c.Request.Context(), userID, eventID, categoryID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// DeleteTicketCategory godoc
// @Summary Delete an unused ticket category (Approved Organizer only)
// @Tags Organizer Events
// @Security BearerAuth
// @Param id path string true "Event UUID"
// @Param catId path string true "Ticket Category UUID"
// @Success 204 "No Content"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/events/{id}/ticket-categories/{catId} [delete]
func (h *EventHandler) DeleteTicketCategory(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}
	categoryID, ok := parseEventUUIDParam(c, "catId", "INVALID_CATEGORY_ID", "Ticket category ID must be a valid UUID")
	if !ok {
		return
	}

	if err := h.eventService.DeleteTicketCategory(c.Request.Context(), userID, eventID, categoryID, c.ClientIP()); err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// AdminListEvents godoc
// @Summary List and filter events for admin moderation (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by event status"
// @Param organizer_id query string false "Filter by organizer profile UUID"
// @Param category query string false "Filter by event category"
// @Param q query string false "Search by event name, location, or organizer name"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.AdminEventResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/events [get]
func (h *EventHandler) AdminListEvents(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var query dto.AdminEventsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid query parameters", nil)
		return
	}

	items, pagination, err := h.eventService.AdminListEvents(c.Request.Context(), adminID, query)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, pagination)
}

// AdminGetEvent godoc
// @Summary Get full event details, categories, gallery, and legal documents for admin review (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Produce json
// @Param id path string true "Event UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/admin/events/{id} [get]
func (h *EventHandler) AdminGetEvent(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	detail, err := h.eventService.AdminGetEvent(c.Request.Context(), adminID, eventID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, detail)
}

// AdminApproveEvent godoc
// @Summary Approve and publish a PENDING_REVIEW event (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.ApproveEventRequest false "Optional reviewer comments"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 422 {object} dto.ErrorResponse
// @Router /api/v1/admin/events/{id}/approve [patch]
func (h *EventHandler) AdminApproveEvent(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.ApproveEventRequest
	if !bindOptionalJSON(c, &req) {
		return
	}

	updated, err := h.eventService.AdminApproveEvent(c.Request.Context(), adminID, eventID, req.Comments, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// AdminRequestEventChanges godoc
// @Summary Request changes on a PENDING_REVIEW event with mandatory comments (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.RequestEventChangesRequest true "Mandatory reviewer comments"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/events/{id}/request-changes [patch]
func (h *EventHandler) AdminRequestEventChanges(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.RequestEventChangesRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.eventService.AdminRequestEventChanges(c.Request.Context(), adminID, eventID, req.Comments, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// AdminRejectEvent godoc
// @Summary Reject a PENDING_REVIEW event with mandatory reason (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.RejectEventRequest true "Mandatory rejection reason"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/events/{id}/reject [patch]
func (h *EventHandler) AdminRejectEvent(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.RejectEventRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.eventService.AdminRejectEvent(c.Request.Context(), adminID, eventID, req.Reason, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// AdminSuspendEvent godoc
// @Summary Suspend an APPROVED event and cascade hold/order/ticket updates (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.SuspendEventRequest true "Mandatory suspension reason"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/events/{id}/suspend [patch]
func (h *EventHandler) AdminSuspendEvent(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.SuspendEventRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.eventService.AdminSuspendEvent(c.Request.Context(), adminID, eventID, req.Reason, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// AdminUnsuspendEvent godoc
// @Summary Reinstate a SUSPENDED event to APPROVED status (Admin only)
// @Tags Admin Events
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Event UUID"
// @Param request body dto.UnsuspendEventRequest false "Optional reinstatement comments"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminEventResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/events/{id}/unsuspend [patch]
func (h *EventHandler) AdminUnsuspendEvent(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	eventID, ok := parseEventUUIDParam(c, "id", "INVALID_EVENT_ID", "Event ID must be a valid UUID")
	if !ok {
		return
	}

	var req dto.UnsuspendEventRequest
	if !bindOptionalJSON(c, &req) {
		return
	}

	updated, err := h.eventService.AdminUnsuspendEvent(c.Request.Context(), adminID, eventID, req.Comments, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

func parseEventUUIDParam(c *gin.Context, paramName, code, message string) (uuid.UUID, bool) {
	parsed, err := uuid.Parse(c.Param(paramName))
	if err != nil || parsed == uuid.Nil {
		RespondError(c, http.StatusBadRequest, code, message, map[string]string{"field": paramName})
		return uuid.Nil, false
	}
	return parsed, true
}

func (h *EventHandler) streamAttachmentDocument(c *gin.Context, meta dto.DocumentDownloadResult) {
	if h.storage == nil {
		RespondInternalError(c)
		return
	}

	rc, err := h.storage.Open(c.Request.Context(), meta.StorageKey)
	if err != nil {
		RespondDomainError(c, err)
		return
	}
	defer func() {
		_ = rc.Close()
	}()

	mimeType := strings.TrimSpace(meta.MimeType)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	c.Header("Content-Type", mimeType)
	c.Header("Content-Disposition", buildAttachmentDisposition(meta.FileName))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private")
	c.Header("Pragma", "no-cache")
	if meta.FileSize > 0 {
		c.Header("Content-Length", strconv.FormatInt(meta.FileSize, 10))
	}

	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

func (h *EventHandler) streamInlineImage(c *gin.Context, meta dto.DocumentDownloadResult) {
	if h.storage == nil {
		RespondInternalError(c)
		return
	}

	if meta.IsPublic {
		if provider, ok := h.storage.(storage.PublicURLProvider); ok {
			if publicURL, hasPublicURL := provider.PublicURL(meta.StorageKey); hasPublicURL {
				c.Header("Cache-Control", "public, max-age=3600")
				c.Redirect(http.StatusTemporaryRedirect, publicURL)
				return
			}
		}
	}

	rc, err := h.storage.Open(c.Request.Context(), meta.StorageKey)
	if err != nil {
		RespondDomainError(c, err)
		return
	}
	defer func() {
		_ = rc.Close()
	}()

	mimeType := strings.TrimSpace(meta.MimeType)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	c.Header("Content-Type", mimeType)
	c.Header("Content-Disposition", buildInlineDisposition(meta.FileName))
	c.Header("X-Content-Type-Options", "nosniff")
	if meta.IsPublic {
		c.Header("Cache-Control", "public, max-age=3600")
	} else {
		c.Header("Cache-Control", "private, no-cache")
	}
	if meta.FileSize > 0 {
		c.Header("Content-Length", strconv.FormatInt(meta.FileSize, 10))
	}

	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

func buildInlineDisposition(rawName string) string {
	base := strings.TrimSpace(filepath.Base(rawName))
	if base == "" || base == "." || base == ".." {
		base = "image"
	}

	var asciiBuilder strings.Builder
	for _, r := range base {
		switch {
		case r == '"' || r == '\\' || r == '\r' || r == '\n' || r == ';':
			asciiBuilder.WriteByte('_')
		case r >= 0x20 && r <= 0x7e && !unicode.IsControl(r):
			asciiBuilder.WriteRune(r)
		default:
			asciiBuilder.WriteByte('_')
		}
	}

	safeASCII := asciiBuilder.String()
	if safeASCII == "" {
		safeASCII = "image"
	}

	encoded := url.PathEscape(base)
	return fmt.Sprintf(`inline; filename="%s"; filename*=UTF-8''%s`, safeASCII, encoded)
}

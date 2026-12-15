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
)

// OrganizerService defines the organizer onboarding, document, and admin review operations required by OrganizerHandler.
type OrganizerService interface {
	CreateProfile(ctx context.Context, userID uuid.UUID, req dto.CreateOrganizerProfileRequest, ipAddress string) (dto.OrganizerProfileResponse, error)
	GetMyProfile(ctx context.Context, userID uuid.UUID) (dto.OrganizerProfileResponse, error)
	UpdateMyProfile(ctx context.Context, userID uuid.UUID, req dto.UpdateOrganizerProfileRequest, ipAddress string) (dto.OrganizerProfileResponse, error)
	UploadDocument(
		ctx context.Context,
		userID uuid.UUID,
		documentType string,
		fileName string,
		reader io.Reader,
		declaredSize int64,
		ipAddress string,
	) (dto.OrganizerDocumentResponse, error)
	DownloadMyDocument(ctx context.Context, userID uuid.UUID, docID uuid.UUID) (dto.DocumentDownloadResult, error)
	DeleteMyDocument(ctx context.Context, userID uuid.UUID, docID uuid.UUID, ipAddress string) error
	AdminListOrganizers(ctx context.Context, query dto.AdminOrganizersQuery) ([]dto.OrganizerProfileResponse, dto.Pagination, error)
	AdminGetOrganizer(ctx context.Context, organizerID uuid.UUID) (dto.OrganizerProfileResponse, error)
	AdminDownloadDocument(ctx context.Context, organizerID uuid.UUID, docID uuid.UUID) (dto.DocumentDownloadResult, error)
	AdminApproveOrganizer(ctx context.Context, adminID uuid.UUID, organizerID uuid.UUID, comments *string, ipAddress string) (dto.OrganizerProfileResponse, error)
	AdminRejectOrganizer(ctx context.Context, adminID uuid.UUID, organizerID uuid.UUID, reason string, ipAddress string) (dto.OrganizerProfileResponse, error)
}

// OrganizerHandler exposes organizer onboarding, document management, and admin organizer review endpoints (§15.2).
type OrganizerHandler struct {
	organizerService OrganizerService
	storage          storage.StorageService
}

// NewOrganizerHandler constructs an OrganizerHandler.
func NewOrganizerHandler(organizerService OrganizerService, storageSvc storage.StorageService) *OrganizerHandler {
	return &OrganizerHandler{
		organizerService: organizerService,
		storage:          storageSvc,
	}
}

// CreateProfile godoc
// @Summary Create organizer profile (Organizer only)
// @Tags Organizers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.CreateOrganizerProfileRequest true "Organizer profile payload"
// @Success 201 {object} dto.SuccessResponse{data=dto.OrganizerProfileResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/organizers [post]
func (h *OrganizerHandler) CreateProfile(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.CreateOrganizerProfileRequest
	if !bindJSON(c, &req) {
		return
	}

	profile, err := h.organizerService.CreateProfile(c.Request.Context(), userID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, profile)
}

// GetMyProfile godoc
// @Summary Get authenticated organizer profile and documents (Organizer only)
// @Tags Organizers
// @Security BearerAuth
// @Produce json
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerProfileResponse}
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/organizers/me [get]
func (h *OrganizerHandler) GetMyProfile(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	profile, err := h.organizerService.GetMyProfile(c.Request.Context(), userID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, profile)
}

// UpdateMyProfile godoc
// @Summary Update organizer profile or resubmit rejected application (Organizer only)
// @Tags Organizers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.UpdateOrganizerProfileRequest true "Updated organizer profile payload"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerProfileResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/organizers/me [put]
func (h *OrganizerHandler) UpdateMyProfile(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.UpdateOrganizerProfileRequest
	if !bindJSON(c, &req) {
		return
	}

	profile, err := h.organizerService.UpdateMyProfile(c.Request.Context(), userID, req, c.ClientIP())
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, profile)
}

// UploadDocument godoc
// @Summary Upload private legal verification document (Organizer only)
// @Tags Organizers
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param document_type formData string true "Legal document category"
// @Param file formData file true "PDF, JPEG, or PNG document (max 10 MB)"
// @Success 201 {object} dto.SuccessResponse{data=dto.OrganizerDocumentResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 413 {object} dto.ErrorResponse
// @Failure 415 {object} dto.ErrorResponse
// @Router /api/v1/organizers/me/documents [post]
func (h *OrganizerHandler) UploadDocument(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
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

	doc, err := h.organizerService.UploadDocument(
		c.Request.Context(),
		userID,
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

// DownloadMyDocument godoc
// @Summary Download an owned organizer legal document (Organizer only)
// @Tags Organizers
// @Security BearerAuth
// @Produce application/octet-stream
// @Param docId path string true "Document UUID"
// @Success 200 {file} binary
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/organizers/me/documents/{docId} [get]
func (h *OrganizerHandler) DownloadMyDocument(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	docID, err := uuid.Parse(c.Param("docId"))
	if err != nil || docID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_DOCUMENT_ID", "Document ID must be a valid UUID", map[string]string{"field": "docId"})
		return
	}

	meta, err := h.organizerService.DownloadMyDocument(c.Request.Context(), userID, docID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	h.streamDocument(c, meta)
}

// DeleteMyDocument godoc
// @Summary Delete an owned organizer legal document while PENDING or REJECTED (Organizer only)
// @Tags Organizers
// @Security BearerAuth
// @Param docId path string true "Document UUID"
// @Success 204 "No Content"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/organizers/me/documents/{docId} [delete]
func (h *OrganizerHandler) DeleteMyDocument(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	docID, err := uuid.Parse(c.Param("docId"))
	if err != nil || docID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_DOCUMENT_ID", "Document ID must be a valid UUID", map[string]string{"field": "docId"})
		return
	}

	if err := h.organizerService.DeleteMyDocument(c.Request.Context(), userID, docID, c.ClientIP()); err != nil {
		RespondDomainError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// AdminListOrganizers godoc
// @Summary List and filter organizer applications (Admin only)
// @Tags Admin Organizers
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by approval status (PENDING, APPROVED, REJECTED)"
// @Param q query string false "Search by organization name, contact email, registration number, or owner"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.OrganizerProfileResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/organizers [get]
func (h *OrganizerHandler) AdminListOrganizers(c *gin.Context) {
	var query dto.AdminOrganizersQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid query parameters", nil)
		return
	}

	items, pagination, err := h.organizerService.AdminListOrganizers(c.Request.Context(), query)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, pagination)
}

// AdminGetOrganizer godoc
// @Summary Get organizer application detail and documents (Admin only)
// @Tags Admin Organizers
// @Security BearerAuth
// @Produce json
// @Param id path string true "Organizer Profile UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerProfileResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/admin/organizers/{id} [get]
func (h *OrganizerHandler) AdminGetOrganizer(c *gin.Context) {
	organizerID, err := uuid.Parse(c.Param("id"))
	if err != nil || organizerID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_ORGANIZER_ID", "Organizer ID must be a valid UUID", map[string]string{"field": "id"})
		return
	}

	detail, err := h.organizerService.AdminGetOrganizer(c.Request.Context(), organizerID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, detail)
}

// AdminDownloadDocument godoc
// @Summary Download an organizer legal document for verification (Admin only)
// @Tags Admin Organizers
// @Security BearerAuth
// @Produce application/octet-stream
// @Param id path string true "Organizer Profile UUID"
// @Param docId path string true "Document UUID"
// @Success 200 {file} binary
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/admin/organizers/{id}/documents/{docId} [get]
func (h *OrganizerHandler) AdminDownloadDocument(c *gin.Context) {
	organizerID, err := uuid.Parse(c.Param("id"))
	if err != nil || organizerID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_ORGANIZER_ID", "Organizer ID must be a valid UUID", map[string]string{"field": "id"})
		return
	}

	docID, err := uuid.Parse(c.Param("docId"))
	if err != nil || docID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_DOCUMENT_ID", "Document ID must be a valid UUID", map[string]string{"field": "docId"})
		return
	}

	meta, err := h.organizerService.AdminDownloadDocument(c.Request.Context(), organizerID, docID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	h.streamDocument(c, meta)
}

// AdminApproveOrganizer godoc
// @Summary Approve a pending organizer application (Admin only)
// @Tags Admin Organizers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Organizer Profile UUID"
// @Param request body dto.ApproveOrganizerRequest false "Optional review comments"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerProfileResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/organizers/{id}/approve [patch]
func (h *OrganizerHandler) AdminApproveOrganizer(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	organizerID, err := uuid.Parse(c.Param("id"))
	if err != nil || organizerID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_ORGANIZER_ID", "Organizer ID must be a valid UUID", map[string]string{"field": "id"})
		return
	}

	var req dto.ApproveOrganizerRequest
	if !bindOptionalJSON(c, &req) {
		return
	}

	updated, err := h.organizerService.AdminApproveOrganizer(
		c.Request.Context(),
		adminID,
		organizerID,
		req.Comments,
		c.ClientIP(),
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

// AdminRejectOrganizer godoc
// @Summary Reject a pending organizer application with reason (Admin only)
// @Tags Admin Organizers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Organizer Profile UUID"
// @Param request body dto.RejectOrganizerRequest true "Mandatory rejection reason"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerProfileResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/organizers/{id}/reject [patch]
func (h *OrganizerHandler) AdminRejectOrganizer(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	organizerID, err := uuid.Parse(c.Param("id"))
	if err != nil || organizerID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_ORGANIZER_ID", "Organizer ID must be a valid UUID", map[string]string{"field": "id"})
		return
	}

	var req dto.RejectOrganizerRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.organizerService.AdminRejectOrganizer(
		c.Request.Context(),
		adminID,
		organizerID,
		req.Reason,
		c.ClientIP(),
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, updated)
}

func bindOptionalJSON(c *gin.Context, dst any) bool {
	if c.Request.Body == nil {
		return true
	}
	if err := c.ShouldBindJSON(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			RespondDomainError(c, err)
			return false
		}
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid or malformed request payload", nil)
		return false
	}
	return true
}

func (h *OrganizerHandler) streamDocument(c *gin.Context, meta dto.DocumentDownloadResult) {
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

func buildAttachmentDisposition(rawName string) string {
	base := strings.TrimSpace(filepath.Base(rawName))
	if base == "" || base == "." || base == ".." {
		base = "document"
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
		safeASCII = "document"
	}

	encoded := url.PathEscape(base)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, safeASCII, encoded)
}

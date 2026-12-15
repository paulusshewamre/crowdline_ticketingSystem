package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
)

// ReportService defines role-scoped SRS operational and financial reporting (FR-17).
type ReportService interface {
	RunOrganizerReport(ctx context.Context, organizerUserID uuid.UUID, reportTypeRaw string, q dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error)
	RunAdminReport(ctx context.Context, reportTypeRaw string, q dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error)
	ExportOrganizerReport(ctx context.Context, organizerUserID uuid.UUID, reportTypeRaw string, q dto.ReportQuery) ([]byte, string, string, error)
	ExportAdminReport(ctx context.Context, reportTypeRaw string, q dto.ReportQuery) ([]byte, string, string, error)
}

// ReportHandler exposes Organizer and Admin SRS report endpoints (§15.5).
type ReportHandler struct {
	service ReportService
}

// NewReportHandler constructs a ReportHandler.
func NewReportHandler(service ReportService) *ReportHandler {
	return &ReportHandler{service: service}
}

// GetOrganizerReport godoc
// @Summary Run a date-filtered SRS report scoped strictly to the authenticated approved organizer
// @Tags Organizer Reports
// @Security BearerAuth
// @Produce json
// @Param reportType path string true "Report slug (events, ticket-sales, transactions, revenue, commissions, ticket-availability, event-performance)"
// @Param from query string false "Start date (YYYY-MM-DD or RFC3339 UTC)"
// @Param to query string false "End date (YYYY-MM-DD or RFC3339 UTC)"
// @Param event_id query string false "Filter by owned event UUID"
// @Param format query string false "Output format (json, pdf, xlsx)" default(json)
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=dto.ReportResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 422 {object} dto.ErrorResponse
// @Router /api/v1/organizer/reports/{reportType} [get]
func (h *ReportHandler) GetOrganizerReport(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var q dto.ReportQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid report query parameters", nil)
		return
	}

	format, ok := dto.ParseReportFormat(q.Format)
	if !ok {
		RespondDomainError(c, domain.NewError(domain.ErrValidation, "INVALID_REPORT_FORMAT", "format must be one of json, pdf, or xlsx", map[string]string{"field": "format"}))
		return
	}

	if format == dto.ReportFormatPDF || format == dto.ReportFormatXLSX {
		data, contentType, filename, err := h.service.ExportOrganizerReport(c.Request.Context(), userID, c.Param("reportType"), q)
		if err != nil {
			RespondDomainError(c, err)
			return
		}
		writeReportDownloadResponse(c, data, contentType, filename)
		return
	}

	report, pagination, err := h.service.RunOrganizerReport(c.Request.Context(), userID, c.Param("reportType"), q)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, report, pagination)
}

// GetAdminReport godoc
// @Summary Run any of the 8 platform-wide SRS operational and financial reports
// @Tags Admin Reports
// @Security BearerAuth
// @Produce json
// @Param reportType path string true "Report slug (organizers, events, ticket-sales, transactions, revenue, commissions, ticket-availability, event-performance)"
// @Param from query string false "Start date (YYYY-MM-DD or RFC3339 UTC)"
// @Param to query string false "End date (YYYY-MM-DD or RFC3339 UTC)"
// @Param organizer_id query string false "Filter by organizer profile UUID"
// @Param event_id query string false "Filter by event UUID"
// @Param format query string false "Output format (json, pdf, xlsx)" default(json)
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=dto.ReportResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 422 {object} dto.ErrorResponse
// @Router /api/v1/admin/reports/{reportType} [get]
func (h *ReportHandler) GetAdminReport(c *gin.Context) {
	var q dto.ReportQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid report query parameters", nil)
		return
	}

	format, ok := dto.ParseReportFormat(q.Format)
	if !ok {
		RespondDomainError(c, domain.NewError(domain.ErrValidation, "INVALID_REPORT_FORMAT", "format must be one of json, pdf, or xlsx", map[string]string{"field": "format"}))
		return
	}

	if format == dto.ReportFormatPDF || format == dto.ReportFormatXLSX {
		data, contentType, filename, err := h.service.ExportAdminReport(c.Request.Context(), c.Param("reportType"), q)
		if err != nil {
			RespondDomainError(c, err)
			return
		}
		writeReportDownloadResponse(c, data, contentType, filename)
		return
	}

	report, pagination, err := h.service.RunAdminReport(c.Request.Context(), c.Param("reportType"), q)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, report, pagination)
}

func writeReportDownloadResponse(c *gin.Context, data []byte, contentType, filename string) {
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", buildAttachmentDisposition(filename))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private")
	c.Header("Pragma", "no-cache")
	c.Header("Content-Length", strconv.Itoa(len(data)))
	c.Data(http.StatusOK, contentType, data)
}

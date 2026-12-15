package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/repositories"
)

const MaxReportExportRows = 10000

// ReportService orchestrates SRS operational/financial reports and PDF/Excel export generation (FR-17, BR-11).
type ReportService struct {
	reportRepo repositories.ReportRepository
	orgRepo    repositories.OrganizerRepository
	eventRepo  repositories.EventRepository
	currency   string
	now        func() time.Time
}

// NewReportService constructs a ReportService.
func NewReportService(
	reportRepo repositories.ReportRepository,
	orgRepo repositories.OrganizerRepository,
	eventRepo repositories.EventRepository,
	currency string,
) (*ReportService, error) {
	if reportRepo == nil || orgRepo == nil || eventRepo == nil {
		return nil, fmt.Errorf("report service requires reportRepo, orgRepo, and eventRepo")
	}
	cur := strings.TrimSpace(strings.ToUpper(currency))
	if cur == "" {
		cur = "ETB"
	}
	return &ReportService{
		reportRepo: reportRepo,
		orgRepo:    orgRepo,
		eventRepo:  eventRepo,
		currency:   cur,
		now:        func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *ReportService) WithClock(now func() time.Time) *ReportService {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *ReportService) RunOrganizerReport(
	ctx context.Context,
	organizerUserID uuid.UUID,
	reportTypeRaw string,
	q dto.ReportQuery,
) (*dto.ReportResponse, dto.Pagination, error) {
	if organizerUserID == uuid.Nil {
		return nil, dto.Pagination{}, domain.ErrUnauthorized
	}

	rt, ok := dto.ParseReportType(reportTypeRaw)
	if !ok {
		return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_REPORT_TYPE", "Unsupported report type", nil)
	}
	if rt == dto.ReportTypeOrganizers {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrForbidden,
			"REPORT_FORBIDDEN_FOR_ORGANIZER",
			"Organizers do not have permission to access platform organizer reports",
			nil,
		)
	}

	profile, err := s.orgRepo.GetByUserID(ctx, organizerUserID)
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	var eventIDPtr *uuid.UUID
	if raw := strings.TrimSpace(q.EventID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_EVENT_ID", "event_id must be a valid UUID", nil)
		}
		ev, err := s.eventRepo.GetByID(ctx, parsed)
		if err != nil {
			return nil, dto.Pagination{}, err
		}
		if ev.OrganizerID != profile.ID {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrForbidden,
				"FORBIDDEN_EVENT_SCOPE",
				"You do not have permission to report on another organizer's event",
				nil,
			)
		}
		eventIDPtr = &parsed
	}

	orgID := profile.ID
	return s.executeReport(ctx, rt, &orgID, eventIDPtr, q)
}

func (s *ReportService) RunAdminReport(
	ctx context.Context,
	reportTypeRaw string,
	q dto.ReportQuery,
) (*dto.ReportResponse, dto.Pagination, error) {
	rt, ok := dto.ParseReportType(reportTypeRaw)
	if !ok {
		return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_REPORT_TYPE", "Unsupported report type", nil)
	}

	var orgIDPtr *uuid.UUID
	if raw := strings.TrimSpace(q.OrganizerID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_ORGANIZER_ID", "organizer_id must be a valid UUID", nil)
		}
		orgIDPtr = &parsed
	}

	var eventIDPtr *uuid.UUID
	if raw := strings.TrimSpace(q.EventID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_EVENT_ID", "event_id must be a valid UUID", nil)
		}
		eventIDPtr = &parsed
	}

	return s.executeReport(ctx, rt, orgIDPtr, eventIDPtr, q)
}

func (s *ReportService) ExportOrganizerReport(
	ctx context.Context,
	organizerUserID uuid.UUID,
	reportTypeRaw string,
	q dto.ReportQuery,
) ([]byte, string, string, error) {
	if organizerUserID == uuid.Nil {
		return nil, "", "", domain.ErrUnauthorized
	}

	format, ok := dto.ParseReportFormat(q.Format)
	if !ok || format == dto.ReportFormatJSON {
		return nil, "", "", domain.NewError(domain.ErrValidation, "INVALID_EXPORT_FORMAT", "format must be pdf or xlsx for report export", nil)
	}

	profile, err := s.orgRepo.GetByUserID(ctx, organizerUserID)
	if err != nil {
		return nil, "", "", err
	}

	report, _, err := s.RunOrganizerReport(ctx, organizerUserID, reportTypeRaw, q)
	if err != nil {
		return nil, "", "", err
	}
	fromPtr, toPtr, _ := dto.ParseDateRange(q.From, q.To)
	return renderReportExportBytes(report, format, ExportMetadata{
		ScopeLabel: profile.OrganizationName,
		From:       fromPtr,
		To:         toPtr,
	})
}

func (s *ReportService) ExportAdminReport(
	ctx context.Context,
	reportTypeRaw string,
	q dto.ReportQuery,
) ([]byte, string, string, error) {
	format, ok := dto.ParseReportFormat(q.Format)
	if !ok || format == dto.ReportFormatJSON {
		return nil, "", "", domain.NewError(domain.ErrValidation, "INVALID_EXPORT_FORMAT", "format must be pdf or xlsx for report export", nil)
	}

	report, _, err := s.RunAdminReport(ctx, reportTypeRaw, q)
	if err != nil {
		return nil, "", "", err
	}
	fromPtr, toPtr, _ := dto.ParseDateRange(q.From, q.To)
	return renderReportExportBytes(report, format, ExportMetadata{
		ScopeLabel: "Platform Admin",
		From:       fromPtr,
		To:         toPtr,
	})
}

func renderReportExportBytes(
	report *dto.ReportResponse,
	format dto.ReportFormat,
	meta ExportMetadata,
) ([]byte, string, string, error) {
	filename := ReportExportFilename(report.ReportType, format, report.GeneratedAt)
	switch format {
	case dto.ReportFormatPDF:
		bytesOut, err := RenderReportPDF(report, meta)
		if err != nil {
			return nil, "", "", err
		}
		return bytesOut, "application/pdf", filename, nil
	case dto.ReportFormatXLSX:
		bytesOut, err := RenderReportXLSX(report, meta)
		if err != nil {
			return nil, "", "", err
		}
		return bytesOut, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename, nil
	default:
		return nil, "", "", domain.NewError(domain.ErrValidation, "INVALID_EXPORT_FORMAT", "format must be pdf or xlsx", nil)
	}
}

func (s *ReportService) executeReport(
	ctx context.Context,
	rt dto.ReportType,
	orgIDPtr, eventIDPtr *uuid.UUID,
	q dto.ReportQuery,
) (*dto.ReportResponse, dto.Pagination, error) {
	format, ok := dto.ParseReportFormat(q.Format)
	if !ok {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_REPORT_FORMAT",
			"format must be one of json, pdf, or xlsx",
			map[string]string{"field": "format"},
		)
	}

	fromPtr, toPtr, err := dto.ParseDateRange(q.From, q.To)
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	page := q.Page
	limit := q.Limit
	if format == dto.ReportFormatJSON {
		if page < 0 {
			return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_PAGINATION", "page must be a positive integer", nil)
		}
		if page == 0 {
			page = 1
		}
		if limit == 0 {
			limit = 20
		}
		if limit < 1 || limit > 100 {
			return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_PAGINATION", "limit must be between 1 and 100", nil)
		}
	} else {
		page = 1
		limit = MaxReportExportRows + 1
	}

	dataset, err := s.reportRepo.RunReport(ctx, repositories.ReportQueryFilter{
		ReportType:  string(rt),
		OrganizerID: orgIDPtr,
		EventID:     eventIDPtr,
		From:        fromPtr,
		To:          toPtr,
		Page:        page,
		Limit:       limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	if format != dto.ReportFormatJSON && (dataset.Total > MaxReportExportRows || len(dataset.Rows) > MaxReportExportRows) {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrSemanticRule,
			"EXPORT_TOO_LARGE",
			fmt.Sprintf("Export exceeds the maximum limit of %d rows; please narrow your date or event filters", MaxReportExportRows),
			map[string]any{"max_rows": MaxReportExportRows, "total_rows": dataset.Total},
		)
	}

	cols := make([]dto.ReportColumn, 0, len(dataset.Columns))
	for _, c := range dataset.Columns {
		cols = append(cols, dto.ReportColumn{
			Key:   c.Key,
			Label: c.Label,
			Type:  c.Type,
		})
	}

	rows := dataset.Rows
	if rows == nil {
		rows = []map[string]any{}
	}

	resp := &dto.ReportResponse{
		ReportType:  rt,
		Title:       dto.ReportDisplayTitle(rt),
		GeneratedAt: s.now(),
		Currency:    s.currency,
		Columns:     cols,
		Rows:        rows,
		Summary:     dataset.Summary,
	}

	var totalPages int64
	if limit > 0 && dataset.Total > 0 {
		totalPages = (dataset.Total + int64(limit) - 1) / int64(limit)
	}
	pagination := dto.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      dataset.Total,
		TotalPages: totalPages,
	}

	return resp, pagination, nil
}

package handlers

import (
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
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

type stubReportService struct {
	orgFn       func(ctx context.Context, organizerUserID uuid.UUID, reportTypeRaw string, q dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error)
	adminFn     func(ctx context.Context, reportTypeRaw string, q dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error)
	exportOrgFn func(ctx context.Context, organizerUserID uuid.UUID, reportTypeRaw string, q dto.ReportQuery) ([]byte, string, string, error)
	exportAdmFn func(ctx context.Context, reportTypeRaw string, q dto.ReportQuery) ([]byte, string, string, error)
}

func (s *stubReportService) RunOrganizerReport(ctx context.Context, organizerUserID uuid.UUID, reportTypeRaw string, q dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error) {
	return s.orgFn(ctx, organizerUserID, reportTypeRaw, q)
}

func (s *stubReportService) RunAdminReport(ctx context.Context, reportTypeRaw string, q dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error) {
	return s.adminFn(ctx, reportTypeRaw, q)
}

func (s *stubReportService) ExportOrganizerReport(ctx context.Context, organizerUserID uuid.UUID, reportTypeRaw string, q dto.ReportQuery) ([]byte, string, string, error) {
	if s.exportOrgFn != nil {
		return s.exportOrgFn(ctx, organizerUserID, reportTypeRaw, q)
	}
	return []byte("%PDF-1.4\n"), "application/pdf", "crowdline-transactions-2026-12-11.pdf", nil
}

func (s *stubReportService) ExportAdminReport(ctx context.Context, reportTypeRaw string, q dto.ReportQuery) ([]byte, string, string, error) {
	if s.exportAdmFn != nil {
		return s.exportAdmFn(ctx, reportTypeRaw, q)
	}
	return []byte("PK\x03\x04"), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "crowdline-organizers-2026-12-11.xlsx", nil
}

func TestReportHandlersJSONAndPermissions(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	orgUserID := uuid.New()
	adminID := uuid.New()
	sample := &dto.ReportResponse{
		ReportType:  dto.ReportTypeTransactions,
		Title:       "Transactions Report",
		GeneratedAt: time.Now().UTC(),
		Currency:    "ETB",
		Columns:     []dto.ReportColumn{{Key: "order_number", Label: "Order #", Type: "text"}},
		Rows:        []map[string]any{{"order_number": "ORD-2026-0001"}},
		Summary:     map[string]any{"total_orders": 1},
	}

	svc := &stubReportService{
		orgFn: func(_ context.Context, _ uuid.UUID, reportTypeRaw string, _ dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error) {
			if reportTypeRaw == "organizers" {
				return nil, dto.Pagination{}, domain.NewError(domain.ErrForbidden, "REPORT_FORBIDDEN_FOR_ORGANIZER", "forbidden", nil)
			}
			return sample, dto.Pagination{Page: 1, Limit: 20, Total: 1, TotalPages: 1}, nil
		},
		adminFn: func(_ context.Context, reportTypeRaw string, _ dto.ReportQuery) (*dto.ReportResponse, dto.Pagination, error) {
			if reportTypeRaw == "bad" {
				return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_REPORT_TYPE", "bad report", nil)
			}
			cp := *sample
			cp.ReportType = dto.ReportType(reportTypeRaw)
			return &cp, dto.Pagination{Page: 1, Limit: 20, Total: 1, TotalPages: 1}, nil
		},
	}

	rh := NewReportHandler(svc)

	r := gin.New()
	r.GET("/api/v1/organizer/reports/:reportType", injectTestAuth(models.RoleOrganizer, orgUserID), middleware.RequireRole(models.RoleOrganizer), rh.GetOrganizerReport)
	r.GET("/api/v1/admin/reports/:reportType", injectTestAuth(models.RoleAdmin, adminID), middleware.RequireRole(models.RoleAdmin), rh.GetAdminReport)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/organizer/reports/transactions?page=1&limit=20", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var env dto.SuccessResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.NotNil(t, env.Pagination)
	require.Equal(t, int64(1), env.Pagination.Total)

	// Organizer blocked on organizers report -> 403
	req = httptest.NewRequest(http.MethodGet, "/api/v1/organizer/reports/organizers", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)

	// Admin invalid reportType -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports/bad", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Admin organizers report -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports/organizers", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// Organizer PDF download -> 200 application/pdf + attachment header
	req = httptest.NewRequest(http.MethodGet, "/api/v1/organizer/reports/transactions?format=pdf", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "application/pdf", rec.Header().Get("Content-Type"))
	require.Contains(t, rec.Header().Get("Content-Disposition"), "crowdline-transactions-2026-12-11.pdf")

	// Admin XLSX download -> 200 xlsx MIME + attachment header
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports/organizers?format=xlsx", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", rec.Header().Get("Content-Type"))
	require.Contains(t, rec.Header().Get("Content-Disposition"), "crowdline-organizers-2026-12-11.xlsx")
}

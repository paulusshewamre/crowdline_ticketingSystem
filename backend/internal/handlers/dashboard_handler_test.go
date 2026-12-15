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

type stubDashboardService struct {
	orgFn   func(ctx context.Context, organizerUserID uuid.UUID, fromRaw, toRaw string) (*dto.OrganizerDashboardResponse, error)
	adminFn func(ctx context.Context, fromRaw, toRaw string) (*dto.AdminDashboardResponse, error)
	payFn   func(ctx context.Context, q dto.AdminPaymentListQuery) ([]dto.AdminPaymentListItem, int64, int, int, error)
}

func (s *stubDashboardService) GetOrganizerDashboard(ctx context.Context, organizerUserID uuid.UUID, fromRaw, toRaw string) (*dto.OrganizerDashboardResponse, error) {
	return s.orgFn(ctx, organizerUserID, fromRaw, toRaw)
}

func (s *stubDashboardService) GetAdminDashboard(ctx context.Context, fromRaw, toRaw string) (*dto.AdminDashboardResponse, error) {
	return s.adminFn(ctx, fromRaw, toRaw)
}

func (s *stubDashboardService) ListAdminPayments(ctx context.Context, q dto.AdminPaymentListQuery) ([]dto.AdminPaymentListItem, int64, int, int, error) {
	return s.payFn(ctx, q)
}

func TestDashboardAndAdminPaymentsHandlers(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	orgUserID := uuid.New()
	adminID := uuid.New()

	dashSvc := &stubDashboardService{
		orgFn: func(_ context.Context, uid uuid.UUID, fromRaw, toRaw string) (*dto.OrganizerDashboardResponse, error) {
			if fromRaw == "bad" {
				return nil, domain.NewError(domain.ErrValidation, "INVALID_DATE_RANGE", "bad date", nil)
			}
			return &dto.OrganizerDashboardResponse{
				ApprovalStatus:   models.ApprovalStatusApproved,
				OrganizationName: "Abebe Events PLC",
				Currency:         "ETB",
				Financials: dto.OrganizerFinancialMetrics{
					SuccessfulTransactions:   2,
					GrossSalesAmount:         "3000.00",
					PlatformCommissionAmount: "150.00",
					NetOrganizerRevenue:      "2850.00",
				},
			}, nil
		},
		adminFn: func(_ context.Context, fromRaw, toRaw string) (*dto.AdminDashboardResponse, error) {
			return &dto.AdminDashboardResponse{
				Currency: "ETB",
				OrganizerCounts: dto.AdminOrganizerCounts{
					Total: 5, Approved: 4, Pending: 1,
				},
			}, nil
		},
		payFn: func(_ context.Context, q dto.AdminPaymentListQuery) ([]dto.AdminPaymentListItem, int64, int, int, error) {
			return []dto.AdminPaymentListItem{
				{
					ID:               uuid.New(),
					OrderID:          uuid.New(),
					OrderNumber:      "ORD-2026-0001",
					OrderStatus:      models.OrderStatusConfirmed,
					EventID:          uuid.New(),
					EventName:        "Addis Jazz",
					Provider:         models.PaymentProviderSkyPay,
					PaymentReference: "PAY-2026-1111",
					Amount:           "1500.00",
					Currency:         "ETB",
					Status:           models.PaymentStatusSuccess,
					CreatedAt:        time.Now().UTC(),
				},
			}, 1, 1, 20, nil
		},
	}

	dh := NewDashboardHandler(dashSvc)
	ph := NewPaymentHandler(&stubPaymentService{}).WithAdminPaymentService(dashSvc)

	// Organizer route
	rOrg := gin.New()
	rOrg.GET("/api/v1/organizer/dashboard", injectTestAuth(models.RoleOrganizer, orgUserID), middleware.RequireRole(models.RoleOrganizer), dh.GetOrganizerDashboard)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/organizer/dashboard?from=2026-12-01&to=2026-12-10", nil)
	rec := httptest.NewRecorder()
	rOrg.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var orgEnv dto.SuccessResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &orgEnv))

	// Invalid date returns 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/organizer/dashboard?from=bad", nil)
	rec = httptest.NewRecorder()
	rOrg.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Customer cannot access organizer or admin dashboard
	rForbidden := gin.New()
	rForbidden.GET("/api/v1/organizer/dashboard", injectTestAuth(models.RoleCustomer, uuid.New()), middleware.RequireRole(models.RoleOrganizer), dh.GetOrganizerDashboard)
	rForbidden.GET("/api/v1/admin/dashboard", injectTestAuth(models.RoleOrganizer, orgUserID), middleware.RequireRole(models.RoleAdmin), dh.GetAdminDashboard)
	rForbidden.GET("/api/v1/admin/payments", injectTestAuth(models.RoleOrganizer, orgUserID), middleware.RequireRole(models.RoleAdmin), ph.AdminListPayments)

	for _, path := range []string{"/api/v1/organizer/dashboard", "/api/v1/admin/dashboard", "/api/v1/admin/payments"} {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		rec = httptest.NewRecorder()
		rForbidden.ServeHTTP(rec, req)
		require.Equal(t, http.StatusForbidden, rec.Code)
	}

	// Admin dashboard & admin payments return 200
	rAdmin := gin.New()
	rAdmin.Use(injectTestAuth(models.RoleAdmin, adminID), middleware.RequireRole(models.RoleAdmin))
	rAdmin.GET("/api/v1/admin/dashboard", dh.GetAdminDashboard)
	rAdmin.GET("/api/v1/admin/payments", ph.AdminListPayments)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard", nil)
	rec = httptest.NewRecorder()
	rAdmin.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/payments?status=SUCCESS", nil)
	rec = httptest.NewRecorder()
	rAdmin.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var payEnv dto.SuccessResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payEnv))
	require.NotNil(t, payEnv.Pagination)
	require.Equal(t, int64(1), payEnv.Pagination.Total)
}

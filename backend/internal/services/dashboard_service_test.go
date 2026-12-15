package services

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type stubAnalyticsOrgRepo struct {
	repositories.OrganizerRepository
	byUser map[uuid.UUID]*models.OrganizerProfile
}

func (r *stubAnalyticsOrgRepo) GetByUserID(_ context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	p, ok := r.byUser[userID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return p, nil
}

type stubAnalyticsRepo struct {
	orgSnapshots map[uuid.UUID]*repositories.OrganizerDashboardSnapshot
	lastOrgID    uuid.UUID
	lastFilter   repositories.AnalyticsDateFilter
	adminSnap    *repositories.AdminDashboardSnapshot
}

func (r *stubAnalyticsRepo) GetOrganizerDashboardData(_ context.Context, organizerID uuid.UUID, filter repositories.AnalyticsDateFilter) (*repositories.OrganizerDashboardSnapshot, error) {
	r.lastOrgID = organizerID
	r.lastFilter = filter
	snap, ok := r.orgSnapshots[organizerID]
	if !ok {
		return &repositories.OrganizerDashboardSnapshot{}, nil
	}
	return snap, nil
}

func (r *stubAnalyticsRepo) GetAdminDashboardData(_ context.Context, filter repositories.AnalyticsDateFilter) (*repositories.AdminDashboardSnapshot, error) {
	r.lastFilter = filter
	return r.adminSnap, nil
}

type stubAdminPaymentQueryRepo struct {
	lastFilter repositories.AdminPaymentListFilter
	items      []repositories.AdminPaymentRecord
	total      int64
}

func (r *stubAdminPaymentQueryRepo) ListAdminPayments(_ context.Context, filter repositories.AdminPaymentListFilter) ([]repositories.AdminPaymentRecord, int64, error) {
	r.lastFilter = filter
	return r.items, r.total, nil
}

func TestDashboardServiceOrganizerIsolationAndMath(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	userA := uuid.New()
	orgA := uuid.New()
	userB := uuid.New()
	orgB := uuid.New()
	eventA := uuid.New()
	orderA := uuid.New()
	payRefA := "PAY-2026-AA11"

	orgRepo := &stubAnalyticsOrgRepo{
		byUser: map[uuid.UUID]*models.OrganizerProfile{
			userA: {ID: orgA, UserID: userA, OrganizationName: "Abebe Events PLC", ApprovalStatus: models.ApprovalStatusApproved},
			userB: {ID: orgB, UserID: userB, OrganizationName: "Other Events PLC", ApprovalStatus: models.ApprovalStatusPending},
		},
	}

	analyticsRepo := &stubAnalyticsRepo{
		orgSnapshots: map[uuid.UUID]*repositories.OrganizerDashboardSnapshot{
			orgA: {
				TotalEvents:            3,
				ApprovedEvents:         2,
				PendingReviewEvents:    1,
				TotalSold:              25,
				TotalAvailable:         75,
				TotalReserved:          2,
				TotalCheckedIn:         18,
				SuccessfulTransactions: 10,
				GrossSalesCents:        250050,
				CommissionCents:        12503,
				NetRevenueCents:        237547,
				SalesByCategory: []repositories.CategorySalesRecord{
					{CategoryName: "VIP", TicketsSold: 10, GrossCents: 150050},
					{CategoryName: "General", TicketsSold: 15, GrossCents: 100000},
				},
				EventPerformance: []repositories.OrganizerEventPerformanceRecord{
					{
						EventID:           eventA,
						EventName:         "Addis Jazz Night",
						Status:            models.EventStatusApproved,
						Capacity:          100,
						SoldQuantity:      25,
						CheckedInQuantity: 18,
						AvailableQuantity: 75,
						NetRevenueCents:   237547,
					},
				},
				RecentTransactions: []repositories.OrganizerRecentTransactionRecord{
					{
						OrderID:          orderA,
						OrderNumber:      "ORD-2026-0001",
						PaymentReference: &payRefA,
						EventID:          eventA,
						EventName:        "Addis Jazz Night",
						CategorySummary:  "VIP",
						Status:           models.OrderStatusConfirmed,
						GrossCents:       150050,
						CommissionCents:  7503,
						NetCents:         142547,
						CreatedAt:        time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC),
					},
				},
			},
			orgB: {
				TotalEvents:            9,
				GrossSalesCents:        999900,
				CommissionCents:        99990,
				NetRevenueCents:        899910,
				SuccessfulTransactions: 99,
			},
		},
	}

	svc, err := NewDashboardService(orgRepo, analyticsRepo, &stubAdminPaymentQueryRepo{}, "etb")
	require.NoError(t, err)

	// Organizer A strictly sees only Org A data and ETB currency
	respA, err := svc.GetOrganizerDashboard(ctx, userA, "2026-12-01", "2026-12-10")
	require.NoError(t, err)
	require.Equal(t, orgA, analyticsRepo.lastOrgID)
	require.Equal(t, "ETB", respA.Currency)
	require.Equal(t, models.ApprovalStatusApproved, respA.ApprovalStatus)
	require.Equal(t, "2500.50", respA.Financials.GrossSalesAmount)
	require.Equal(t, "125.03", respA.Financials.PlatformCommissionAmount)
	require.Equal(t, "2375.47", respA.Financials.NetOrganizerRevenue)
	require.Len(t, respA.SalesByCategory, 2)
	require.Equal(t, "60.01", respA.SalesByCategory[0].Percentage)
	require.Equal(t, "39.99", respA.SalesByCategory[1].Percentage)
	require.NotNil(t, respA.Filter.From)
	require.NotNil(t, respA.Filter.To)
	require.Equal(t, 23, respA.Filter.To.Hour())

	// Organizer B (even PENDING) is isolated to Org B
	respB, err := svc.GetOrganizerDashboard(ctx, userB, "", "")
	require.NoError(t, err)
	require.Equal(t, orgB, analyticsRepo.lastOrgID)
	require.Equal(t, models.ApprovalStatusPending, respB.ApprovalStatus)
	require.Equal(t, int64(99), respB.Financials.SuccessfulTransactions)

	// Invalid date range from > to -> 400 validation
	_, err = svc.GetOrganizerDashboard(ctx, userA, "2026-12-15", "2026-12-10")
	require.ErrorIs(t, err, domain.ErrValidation)

	// Malformed date -> 400 validation
	_, err = svc.GetOrganizerDashboard(ctx, userA, "not-a-date", "")
	require.ErrorIs(t, err, domain.ErrValidation)
}

func TestDashboardServiceAdminAndPayments(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	orgID := uuid.New()
	evID := uuid.New()
	payID := uuid.New()
	orderID := uuid.New()
	now := time.Now().UTC()

	analyticsRepo := &stubAnalyticsRepo{
		adminSnap: &repositories.AdminDashboardSnapshot{
			TotalOrganizers:             12,
			ApprovedOrganizers:          9,
			PendingOrganizers:           2,
			RejectedOrganizers:          1,
			TotalEvents:                 20,
			ApprovedEvents:              15,
			TotalCustomers:              100,
			ActiveCustomers:             95,
			TotalTicketsSold:            400,
			TotalTicketsUsed:            310,
			SuccessfulPayments:          180,
			FailedPayments:              15,
			PendingOrUnknownPayments:    3,
			RefundRequiredOrders:        2,
			GrossTransactionVolumeCents: 1000000,
			PlatformCommissionCents:     50000,
			NetPayoutLiabilityCents:     950000,
			VolumeSeries: []repositories.VolumeSeriesRecord{
				{Date: "2026-12-10", GrossCents: 600000, CommissionCents: 30000, SuccessfulCount: 100},
				{Date: "2026-12-11", GrossCents: 400000, CommissionCents: 20000, SuccessfulCount: 80},
			},
			TopOrganizers: []repositories.AdminTopOrganizerRecord{
				{OrganizerID: orgID, OrganizationName: "Abebe Events PLC", ApprovedEvents: 5, TicketsSold: 250, GrossCents: 750000, CommissionCents: 37500},
			},
			TopEvents: []repositories.AdminTopEventRecord{
				{EventID: evID, EventName: "Millennium Expo", Location: "Addis Ababa", OrganizationName: "Abebe Events PLC", Status: models.EventStatusApproved, SoldQuantity: 250, Capacity: 500, CheckedInQuantity: 200, GrossCents: 750000},
			},
		},
	}

	payRepo := &stubAdminPaymentQueryRepo{
		items: []repositories.AdminPaymentRecord{
			{
				Payment: models.Payment{
					ID:               payID,
					OrderID:          orderID,
					Provider:         models.PaymentProviderSkyPay,
					PaymentReference: "PAY-2026-1111",
					Amount:           "1500.00",
					Currency:         "ETB",
					Status:           models.PaymentStatusInitiationUnknown,
					CreatedAt:        now,
				},
				OrderNumber: "ORD-2026-0099",
				OrderStatus: models.OrderStatusPending,
				EventID:     evID,
				EventName:   "Millennium Expo",
			},
		},
		total: 1,
	}

	svc, err := NewDashboardService(&stubAnalyticsOrgRepo{}, analyticsRepo, payRepo, "ETB")
	require.NoError(t, err)

	adminDash, err := svc.GetAdminDashboard(ctx, "2026-12-01", "2026-12-11")
	require.NoError(t, err)
	require.Equal(t, "10000.00", adminDash.PaymentAndFinancialMetrics.GrossTransactionVolume)
	require.Equal(t, "500.00", adminDash.PaymentAndFinancialMetrics.TotalPlatformCommission)
	require.Equal(t, "9500.00", adminDash.PaymentAndFinancialMetrics.NetOrganizerPayoutLiability)
	require.Len(t, adminDash.VolumeSeries, 2)
	require.Len(t, adminDash.TopOrganizers, 1)
	require.Len(t, adminDash.TopEvents, 1)

	items, total, page, limit, err := svc.ListAdminPayments(ctx, dto.AdminPaymentListQuery{
		Status:  "initiation_unknown",
		OrderID: orderID.String(),
		Query:   "PAY-2026",
		From:    "2026-12-01",
		To:      "2026-12-11",
		Page:    1,
		Limit:   20,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, 1, page)
	require.Equal(t, 20, limit)
	require.Len(t, items, 1)
	require.Equal(t, models.PaymentStatusInitiationUnknown, items[0].Status)
	require.Equal(t, "ORD-2026-0099", items[0].OrderNumber)

	// Invalid status filter -> ErrValidation
	_, _, _, _, err = svc.ListAdminPayments(ctx, dto.AdminPaymentListQuery{Status: "BOGUS"})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Invalid order_id -> ErrValidation
	_, _, _, _, err = svc.ListAdminPayments(ctx, dto.AdminPaymentListQuery{OrderID: "not-a-uuid"})
	require.ErrorIs(t, err, domain.ErrValidation)
}

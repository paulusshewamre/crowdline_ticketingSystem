package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

// DashboardService serves organizer-isolated and admin platform dashboards plus admin payment monitoring (FR-14, FR-15, BR-10).
type DashboardService struct {
	orgRepo       repositories.OrganizerRepository
	analyticsRepo repositories.AnalyticsRepository
	adminPayRepo  repositories.AdminPaymentQueryRepository
	currency      string
}

// NewDashboardService constructs a DashboardService.
func NewDashboardService(
	orgRepo repositories.OrganizerRepository,
	analyticsRepo repositories.AnalyticsRepository,
	adminPayRepo repositories.AdminPaymentQueryRepository,
	currency string,
) (*DashboardService, error) {
	if orgRepo == nil || analyticsRepo == nil || adminPayRepo == nil {
		return nil, fmt.Errorf("dashboard service requires orgRepo, analyticsRepo, and adminPayRepo")
	}
	cur := strings.TrimSpace(strings.ToUpper(currency))
	if cur == "" {
		cur = "ETB"
	}
	return &DashboardService{
		orgRepo:       orgRepo,
		analyticsRepo: analyticsRepo,
		adminPayRepo:  adminPayRepo,
		currency:      cur,
	}, nil
}

func (s *DashboardService) GetOrganizerDashboard(
	ctx context.Context,
	organizerUserID uuid.UUID,
	fromRaw, toRaw string,
) (*dto.OrganizerDashboardResponse, error) {
	if organizerUserID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}

	fromPtr, toPtr, err := dto.ParseDateRange(fromRaw, toRaw)
	if err != nil {
		return nil, err
	}

	profile, err := s.orgRepo.GetByUserID(ctx, organizerUserID)
	if err != nil {
		return nil, err
	}

	snap, err := s.analyticsRepo.GetOrganizerDashboardData(ctx, profile.ID, repositories.AnalyticsDateFilter{
		From: fromPtr,
		To:   toPtr,
	})
	if err != nil {
		return nil, err
	}

	if snap.GrossSalesCents != snap.CommissionCents+snap.NetRevenueCents {
		return nil, fmt.Errorf("organizer financial aggregate invariant violated: gross=%d commission=%d net=%d",
			snap.GrossSalesCents, snap.CommissionCents, snap.NetRevenueCents)
	}

	salesByCat := make([]dto.CategorySalesPoint, 0, len(snap.SalesByCategory))
	var totalCategoryGross int64
	for _, cat := range snap.SalesByCategory {
		totalCategoryGross += cat.GrossCents
	}
	for _, cat := range snap.SalesByCategory {
		var pctBps int64
		if totalCategoryGross > 0 {
			pctBps = (cat.GrossCents*10000 + totalCategoryGross/2) / totalCategoryGross
		}
		salesByCat = append(salesByCat, dto.CategorySalesPoint{
			CategoryName: cat.CategoryName,
			TicketsSold:  cat.TicketsSold,
			GrossAmount:  dto.FormatCents(cat.GrossCents),
			Percentage:   dto.FormatBasisPointsRate(pctBps),
		})
	}

	perf := make([]dto.OrganizerEventPerformanceRow, 0, len(snap.EventPerformance))
	for _, item := range snap.EventPerformance {
		perf = append(perf, dto.OrganizerEventPerformanceRow{
			EventID:           item.EventID,
			EventName:         item.EventName,
			Status:            item.Status,
			Capacity:          item.Capacity,
			SoldQuantity:      item.SoldQuantity,
			CheckedInQuantity: item.CheckedInQuantity,
			AvailableQuantity: item.AvailableQuantity,
			NetRevenue:        dto.FormatCents(item.NetRevenueCents),
		})
	}

	recent := make([]dto.OrganizerRecentTransactionRow, 0, len(snap.RecentTransactions))
	for _, item := range snap.RecentTransactions {
		if item.Status == models.OrderStatusConfirmed && item.GrossCents != item.CommissionCents+item.NetCents {
			return nil, fmt.Errorf("recent transaction invariant violated for order %s", item.OrderID)
		}
		recent = append(recent, dto.OrganizerRecentTransactionRow{
			OrderID:          item.OrderID,
			OrderNumber:      item.OrderNumber,
			PaymentReference: item.PaymentReference,
			EventID:          item.EventID,
			EventName:        item.EventName,
			CategorySummary:  item.CategorySummary,
			Status:           item.Status,
			GrossAmount:      dto.FormatCents(item.GrossCents),
			CommissionAmount: dto.FormatCents(item.CommissionCents),
			NetAmount:        dto.FormatCents(item.NetCents),
			CreatedAt:        item.CreatedAt,
		})
	}

	return &dto.OrganizerDashboardResponse{
		ApprovalStatus:   profile.ApprovalStatus,
		OrganizationName: profile.OrganizationName,
		Currency:         s.currency,
		Filter: dto.DateRangeFilter{
			From: fromPtr,
			To:   toPtr,
		},
		EventCounts: dto.OrganizerEventCounts{
			Total:            snap.TotalEvents,
			Draft:            snap.DraftEvents,
			PendingReview:    snap.PendingReviewEvents,
			ChangesRequested: snap.ChangesRequestedEvents,
			Approved:         snap.ApprovedEvents,
			Rejected:         snap.RejectedEvents,
			Suspended:        snap.SuspendedEvents,
		},
		TicketMetrics: dto.OrganizerTicketMetrics{
			TotalSold:      snap.TotalSold,
			TotalAvailable: snap.TotalAvailable,
			TotalReserved:  snap.TotalReserved,
			TotalCheckedIn: snap.TotalCheckedIn,
		},
		Financials: dto.OrganizerFinancialMetrics{
			SuccessfulTransactions:   snap.SuccessfulTransactions,
			GrossSalesAmount:         dto.FormatCents(snap.GrossSalesCents),
			PlatformCommissionAmount: dto.FormatCents(snap.CommissionCents),
			NetOrganizerRevenue:      dto.FormatCents(snap.NetRevenueCents),
		},
		SalesByCategory:    salesByCat,
		EventPerformance:   perf,
		RecentTransactions: recent,
	}, nil
}

func (s *DashboardService) GetAdminDashboard(
	ctx context.Context,
	fromRaw, toRaw string,
) (*dto.AdminDashboardResponse, error) {
	fromPtr, toPtr, err := dto.ParseDateRange(fromRaw, toRaw)
	if err != nil {
		return nil, err
	}

	snap, err := s.analyticsRepo.GetAdminDashboardData(ctx, repositories.AnalyticsDateFilter{
		From: fromPtr,
		To:   toPtr,
	})
	if err != nil {
		return nil, err
	}

	if snap.GrossTransactionVolumeCents != snap.PlatformCommissionCents+snap.NetPayoutLiabilityCents {
		return nil, fmt.Errorf("admin financial aggregate invariant violated: gross=%d commission=%d net=%d",
			snap.GrossTransactionVolumeCents, snap.PlatformCommissionCents, snap.NetPayoutLiabilityCents)
	}

	series := make([]dto.VolumeSeriesPoint, 0, len(snap.VolumeSeries))
	for _, pt := range snap.VolumeSeries {
		series = append(series, dto.VolumeSeriesPoint{
			Date:             pt.Date,
			GrossVolume:      dto.FormatCents(pt.GrossCents),
			CommissionAmount: dto.FormatCents(pt.CommissionCents),
			SuccessfulCount:  pt.SuccessfulCount,
		})
	}

	topOrgs := make([]dto.AdminTopOrganizerRow, 0, len(snap.TopOrganizers))
	for _, org := range snap.TopOrganizers {
		topOrgs = append(topOrgs, dto.AdminTopOrganizerRow{
			OrganizerID:      org.OrganizerID,
			OrganizationName: org.OrganizationName,
			ApprovedEvents:   org.ApprovedEvents,
			TicketsSold:      org.TicketsSold,
			GrossVolume:      dto.FormatCents(org.GrossCents),
			CommissionAmount: dto.FormatCents(org.CommissionCents),
		})
	}

	topEvents := make([]dto.AdminTopEventRow, 0, len(snap.TopEvents))
	for _, ev := range snap.TopEvents {
		topEvents = append(topEvents, dto.AdminTopEventRow{
			EventID:           ev.EventID,
			EventName:         ev.EventName,
			Location:          ev.Location,
			OrganizationName:  ev.OrganizationName,
			Status:            ev.Status,
			SoldQuantity:      ev.SoldQuantity,
			Capacity:          ev.Capacity,
			CheckedInQuantity: ev.CheckedInQuantity,
			GrossVolume:       dto.FormatCents(ev.GrossCents),
		})
	}

	return &dto.AdminDashboardResponse{
		Currency: s.currency,
		Filter: dto.DateRangeFilter{
			From: fromPtr,
			To:   toPtr,
		},
		OrganizerCounts: dto.AdminOrganizerCounts{
			Total:    snap.TotalOrganizers,
			Approved: snap.ApprovedOrganizers,
			Pending:  snap.PendingOrganizers,
			Rejected: snap.RejectedOrganizers,
		},
		EventCounts: dto.OrganizerEventCounts{
			Total:            snap.TotalEvents,
			Draft:            snap.DraftEvents,
			PendingReview:    snap.PendingReviewEvents,
			ChangesRequested: snap.ChangesRequestedEvents,
			Approved:         snap.ApprovedEvents,
			Rejected:         snap.RejectedEvents,
			Suspended:        snap.SuspendedEvents,
		},
		CustomerAndTicketMetrics: dto.AdminCustomerTicketMetrics{
			TotalCustomers:   snap.TotalCustomers,
			ActiveCustomers:  snap.ActiveCustomers,
			TotalTicketsSold: snap.TotalTicketsSold,
			TotalTicketsUsed: snap.TotalTicketsUsed,
		},
		PaymentAndFinancialMetrics: dto.AdminFinancialMetrics{
			SuccessfulPayments:          snap.SuccessfulPayments,
			FailedPayments:              snap.FailedPayments,
			PendingOrUnknownPayments:    snap.PendingOrUnknownPayments,
			RefundRequiredOrders:        snap.RefundRequiredOrders,
			GrossTransactionVolume:      dto.FormatCents(snap.GrossTransactionVolumeCents),
			TotalPlatformCommission:     dto.FormatCents(snap.PlatformCommissionCents),
			NetOrganizerPayoutLiability: dto.FormatCents(snap.NetPayoutLiabilityCents),
		},
		VolumeSeries:  series,
		TopOrganizers: topOrgs,
		TopEvents:     topEvents,
	}, nil
}

func (s *DashboardService) ListAdminPayments(
	ctx context.Context,
	q dto.AdminPaymentListQuery,
) ([]dto.AdminPaymentListItem, int64, int, int, error) {
	var statusPtr *models.PaymentStatus
	if raw := strings.TrimSpace(strings.ToUpper(q.Status)); raw != "" {
		st := models.PaymentStatus(raw)
		if !st.IsValid() {
			return nil, 0, 0, 0, domain.NewError(
				domain.ErrValidation,
				"INVALID_PAYMENT_STATUS",
				"status must be a valid payment status",
				map[string]string{"field": "status"},
			)
		}
		statusPtr = &st
	}

	var orderIDPtr *uuid.UUID
	if raw := strings.TrimSpace(q.OrderID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			return nil, 0, 0, 0, domain.NewError(
				domain.ErrValidation,
				"INVALID_ORDER_ID",
				"order_id must be a valid UUID",
				map[string]string{"field": "order_id"},
			)
		}
		orderIDPtr = &parsed
	}

	fromPtr, toPtr, err := dto.ParseDateRange(q.From, q.To)
	if err != nil {
		return nil, 0, 0, 0, err
	}

	page := q.Page
	if page <= 0 {
		page = 1
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}

	records, total, err := s.adminPayRepo.ListAdminPayments(ctx, repositories.AdminPaymentListFilter{
		Status:  statusPtr,
		OrderID: orderIDPtr,
		Query:   strings.TrimSpace(q.Query),
		From:    fromPtr,
		To:      toPtr,
		Page:    page,
		Limit:   limit,
	})
	if err != nil {
		return nil, 0, 0, 0, err
	}

	out := make([]dto.AdminPaymentListItem, 0, len(records))
	for _, rec := range records {
		out = append(out, dto.AdminPaymentListItem{
			ID:                rec.Payment.ID,
			OrderID:           rec.Payment.OrderID,
			OrderNumber:       rec.OrderNumber,
			OrderStatus:       rec.OrderStatus,
			EventID:           rec.EventID,
			EventName:         rec.EventName,
			Provider:          rec.Payment.Provider,
			PaymentReference:  rec.Payment.PaymentReference,
			ProviderReference: rec.Payment.ProviderReference,
			Amount:            rec.Payment.Amount,
			Currency:          rec.Payment.Currency,
			Status:            rec.Payment.Status,
			FailureReason:     rec.Payment.FailureReason,
			VerifiedAt:        rec.Payment.VerifiedAt,
			CreatedAt:         rec.Payment.CreatedAt,
		})
	}
	return out, total, page, limit, nil
}

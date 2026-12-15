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

type stubReportRepo struct {
	lastFilter repositories.ReportQueryFilter
	dataset    *repositories.ReportDataset
}

func (r *stubReportRepo) RunReport(_ context.Context, filter repositories.ReportQueryFilter) (*repositories.ReportDataset, error) {
	r.lastFilter = filter
	return r.dataset, nil
}

func TestReportServiceScopingAndValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	orgUserA := uuid.New()
	orgProfileA := uuid.New()
	orgProfileB := uuid.New()
	eventA := uuid.New()
	eventB := uuid.New()

	orgRepo := &stubAnalyticsOrgRepo{
		byUser: map[uuid.UUID]*models.OrganizerProfile{
			orgUserA: {ID: orgProfileA, UserID: orgUserA, OrganizationName: "Abebe Events PLC", ApprovalStatus: models.ApprovalStatusApproved},
		},
	}
	eventRepo := &memCommEventRepo{
		events: map[uuid.UUID]*models.Event{
			eventA: {ID: eventA, OrganizerID: orgProfileA, Name: "Addis Jazz"},
			eventB: {ID: eventB, OrganizerID: orgProfileB, Name: "Other Org Event"},
		},
	}
	repo := &stubReportRepo{
		dataset: &repositories.ReportDataset{
			Columns: []repositories.ReportColumnSpec{
				{Key: "order_number", Label: "Order #", Type: "text"},
				{Key: "gross_amount", Label: "Gross (ETB)", Type: "currency"},
			},
			Rows: []map[string]any{
				{"order_number": "ORD-2026-0001", "gross_amount": "1500.00"},
			},
			Summary: map[string]any{"gross_sales_amount": "1500.00"},
			Total:   1,
		},
	}

	svc, err := NewReportService(repo, orgRepo, eventRepo, "etb")
	require.NoError(t, err)
	fixedNow := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	svc.WithClock(func() time.Time { return fixedNow })

	// Organizer cannot run admin-only organizers report
	_, _, err = svc.RunOrganizerReport(ctx, orgUserA, "organizers", dto.ReportQuery{})
	require.ErrorIs(t, err, domain.ErrForbidden)

	// Organizer cannot pass event_id belonging to another organizer
	_, _, err = svc.RunOrganizerReport(ctx, orgUserA, "transactions", dto.ReportQuery{EventID: eventB.String()})
	require.ErrorIs(t, err, domain.ErrForbidden)

	// Organizer valid request scopes to orgProfileA & eventA
	resp, pg, err := svc.RunOrganizerReport(ctx, orgUserA, "transactions", dto.ReportQuery{
		EventID: eventA.String(),
		From:    "2026-12-01",
		To:      "2026-12-11",
		Page:    1,
		Limit:   25,
	})
	require.NoError(t, err)
	require.NotNil(t, repo.lastFilter.OrganizerID)
	require.Equal(t, orgProfileA, *repo.lastFilter.OrganizerID)
	require.Equal(t, "ETB", resp.Currency)
	require.Equal(t, dto.ReportTypeTransactions, resp.ReportType)
	require.Equal(t, fixedNow, resp.GeneratedAt)
	require.Equal(t, int64(1), pg.Total)
	require.Equal(t, 25, pg.Limit)

	// Admin supports all 8 report slugs
	adminSlugs := []string{
		"organizers", "events", "ticket-sales", "transactions",
		"revenue", "commissions", "ticket-availability", "event-performance",
	}
	for _, slug := range adminSlugs {
		out, _, runErr := svc.RunAdminReport(ctx, slug, dto.ReportQuery{OrganizerID: orgProfileB.String()})
		require.NoError(t, runErr)
		require.Equal(t, dto.ReportType(slug), out.ReportType)
	}

	// Unknown slug -> 400 validation
	_, _, err = svc.RunAdminReport(ctx, "unknown-report", dto.ReportQuery{})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Invalid format -> 400 validation
	_, _, err = svc.RunAdminReport(ctx, "revenue", dto.ReportQuery{Format: "csv"})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Invalid pagination -> 400 validation
	_, _, err = svc.RunAdminReport(ctx, "revenue", dto.ReportQuery{Limit: 101})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Export over MaxReportExportRows -> 422 semantic rule
	repo.dataset.Total = MaxReportExportRows + 1
	_, _, err = svc.RunAdminReport(ctx, "transactions", dto.ReportQuery{Format: "xlsx"})
	require.ErrorIs(t, err, domain.ErrSemanticRule)
}

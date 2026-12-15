package repositories

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type GORMReportRepository struct {
	db *gorm.DB
}

func NewReportRepository(db *gorm.DB) *GORMReportRepository {
	return &GORMReportRepository{db: db}
}

func (r *GORMReportRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func formatMinorUnits(cents int64) string {
	if cents < 0 {
		abs := uint64(-cents)
		return fmt.Sprintf("-%d.%02d", abs/100, abs%100)
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func formatPercentBasisPoints(numerator, denominator int64) string {
	if denominator <= 0 || numerator <= 0 {
		return "0.00"
	}
	bps := (numerator*10000 + denominator/2) / denominator
	if bps > 10000 {
		bps = 10000
	}
	return fmt.Sprintf("%d.%02d", bps/100, bps%100)
}

func sanitizeReportPaging(rawPage, rawLimit int) (int, int, int, error) {
	page := rawPage
	if page < 1 {
		page = 1
	}
	limit := rawLimit
	if limit < 1 {
		limit = 20
	}
	if page-1 > math.MaxInt/limit {
		return 0, 0, 0, domain.NewError(domain.ErrValidation, "INVALID_PAGE", "Page number exceeds supported offset", nil)
	}
	return page, limit, (page - 1) * limit, nil
}

func (r *GORMReportRepository) RunReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	switch strings.ToLower(strings.TrimSpace(filter.ReportType)) {
	case "organizers":
		return r.runOrganizersReport(ctx, filter)
	case "events":
		return r.runEventsReport(ctx, filter)
	case "ticket-sales":
		return r.runTicketSalesReport(ctx, filter)
	case "transactions":
		return r.runTransactionsReport(ctx, filter)
	case "revenue":
		return r.runRevenueReport(ctx, filter)
	case "commissions":
		return r.runCommissionsReport(ctx, filter)
	case "ticket-availability":
		return r.runTicketAvailabilityReport(ctx, filter)
	case "event-performance":
		return r.runEventPerformanceReport(ctx, filter)
	default:
		return nil, domain.NewError(domain.ErrValidation, "INVALID_REPORT_TYPE", "Unsupported report type", nil)
	}
}

func (r *GORMReportRepository) runOrganizersReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	dateArgs := []any{}
	dateClause := appendDateBounds("o.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &dateArgs)

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND op.id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}

	var summary struct {
		TotalOrganizers    int64 `gorm:"column:total_organizers"`
		ApprovedOrganizers int64 `gorm:"column:approved_organizers"`
		TotalTicketsSold   int64 `gorm:"column:total_tickets_sold"`
		GrossCents         int64 `gorm:"column:gross_cents"`
		CommissionCents    int64 `gorm:"column:commission_cents"`
	}
	sumQuery := `
		WITH org_base AS (
			SELECT
				op.id,
				op.approval_status,
				COALESCE(tix.tickets_sold, 0) AS tickets_sold,
				COALESCE(rev.gross_cents, 0) AS gross_cents,
				COALESCE(rev.commission_cents, 0) AS commission_cents
			FROM organizer_profiles op
			LEFT JOIN (
				SELECT ev.organizer_id, COALESCE(SUM(oi.quantity), 0) AS tickets_sold
				FROM order_items oi
				JOIN orders o ON o.id = oi.order_id
				JOIN events ev ON ev.id = o.event_id
				WHERE o.status = 'CONFIRMED'` + dateClause + `
				GROUP BY ev.organizer_id
			) tix ON tix.organizer_id = op.id
			LEFT JOIN (
				SELECT
					ev.organizer_id,
					SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
					SUM(ROUND(cr.commission_amount * 100)::BIGINT) AS commission_cents
				FROM commission_records cr
				JOIN orders o ON o.id = cr.order_id
				JOIN events ev ON ev.id = o.event_id
				WHERE o.status = 'CONFIRMED'` + dateClause + `
				GROUP BY ev.organizer_id
			) rev ON rev.organizer_id = op.id
			` + whereSQL + `
		)
		SELECT
			COUNT(*) AS total_organizers,
			COUNT(*) FILTER (WHERE approval_status = 'APPROVED') AS approved_organizers,
			COALESCE(SUM(tickets_sold), 0) AS total_tickets_sold,
			COALESCE(SUM(gross_cents), 0) AS gross_cents,
			COALESCE(SUM(commission_cents), 0) AS commission_cents
		FROM org_base
	`
	sumArgs := append(append([]any{}, dateArgs...), dateArgs...)
	sumArgs = append(sumArgs, whereArgs...)
	if err := conn.Raw(sumQuery, sumArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		OrganizerID      uuid.UUID             `gorm:"column:organizer_id"`
		OrganizationName string                `gorm:"column:organization_name"`
		OrganizationType *string               `gorm:"column:organization_type"`
		ApprovalStatus   models.ApprovalStatus `gorm:"column:approval_status"`
		TotalEvents      int64                 `gorm:"column:total_events"`
		ApprovedEvents   int64                 `gorm:"column:approved_events"`
		TicketsSold      int64                 `gorm:"column:tickets_sold"`
		GrossCents       int64                 `gorm:"column:gross_cents"`
		CommissionCents  int64                 `gorm:"column:commission_cents"`
		CreatedAt        time.Time             `gorm:"column:created_at"`
	}
	listQuery := `
		SELECT
			op.id AS organizer_id,
			op.organization_name,
			op.organization_type,
			op.approval_status,
			COALESCE(ev_agg.total_events, 0) AS total_events,
			COALESCE(ev_agg.approved_events, 0) AS approved_events,
			COALESCE(tix.tickets_sold, 0) AS tickets_sold,
			COALESCE(rev.gross_cents, 0) AS gross_cents,
			COALESCE(rev.commission_cents, 0) AS commission_cents,
			op.created_at
		FROM organizer_profiles op
		LEFT JOIN (
			SELECT
				organizer_id,
				COUNT(*) AS total_events,
				COUNT(*) FILTER (WHERE status = 'APPROVED') AS approved_events
			FROM events
			GROUP BY organizer_id
		) ev_agg ON ev_agg.organizer_id = op.id
		LEFT JOIN (
			SELECT ev.organizer_id, COALESCE(SUM(oi.quantity), 0) AS tickets_sold
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			JOIN events ev ON ev.id = o.event_id
			WHERE o.status = 'CONFIRMED'` + dateClause + `
			GROUP BY ev.organizer_id
		) tix ON tix.organizer_id = op.id
		LEFT JOIN (
			SELECT
				ev.organizer_id,
				SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
				SUM(ROUND(cr.commission_amount * 100)::BIGINT) AS commission_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			JOIN events ev ON ev.id = o.event_id
			WHERE o.status = 'CONFIRMED'` + dateClause + `
			GROUP BY ev.organizer_id
		) rev ON rev.organizer_id = op.id
		` + whereSQL + `
		ORDER BY gross_cents DESC, op.created_at DESC
		LIMIT ? OFFSET ?
	`
	listArgs := append(append([]any{}, sumArgs...), limit, offset)
	if err := conn.Raw(listQuery, listArgs...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		orgType := ""
		if r.OrganizationType != nil {
			orgType = *r.OrganizationType
		}
		rows = append(rows, map[string]any{
			"organizer_id":        r.OrganizerID,
			"organization_name":   r.OrganizationName,
			"organization_type":   orgType,
			"approval_status":     r.ApprovalStatus,
			"total_events":        r.TotalEvents,
			"approved_events":     r.ApprovedEvents,
			"tickets_sold":        r.TicketsSold,
			"gross_sales":         formatMinorUnits(r.GrossCents),
			"platform_commission": formatMinorUnits(r.CommissionCents),
			"created_at":          r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "organization_name", Label: "Organization", Type: "text"},
			{Key: "organization_type", Label: "Type", Type: "text"},
			{Key: "approval_status", Label: "Status", Type: "text"},
			{Key: "total_events", Label: "Total Events", Type: "number"},
			{Key: "approved_events", Label: "Approved Events", Type: "number"},
			{Key: "tickets_sold", Label: "Tickets Sold", Type: "number"},
			{Key: "gross_sales", Label: "Gross Sales (ETB)", Type: "currency"},
			{Key: "platform_commission", Label: "Commission (ETB)", Type: "currency"},
			{Key: "created_at", Label: "Registered At", Type: "datetime"},
		},
		Rows:  rows,
		Total: summary.TotalOrganizers,
		Summary: map[string]any{
			"total_organizers":           summary.TotalOrganizers,
			"approved_organizers":        summary.ApprovedOrganizers,
			"total_tickets_sold":         summary.TotalTicketsSold,
			"gross_sales_amount":         formatMinorUnits(summary.GrossCents),
			"platform_commission_amount": formatMinorUnits(summary.CommissionCents),
		},
	}, nil
}

func (r *GORMReportRepository) runEventsReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}
	whereSQL += appendDateBounds("ev.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &whereArgs)

	var summary struct {
		TotalEvents           int64 `gorm:"column:total_events"`
		TotalCapacity         int64 `gorm:"column:total_capacity"`
		TotalTicketsSold      int64 `gorm:"column:total_tickets_sold"`
		TotalTicketsAvailable int64 `gorm:"column:total_tickets_available"`
		GrossCents            int64 `gorm:"column:gross_cents"`
	}
	sumQuery := `
		SELECT
			COUNT(*) AS total_events,
			COALESCE(SUM(ev.capacity), 0) AS total_capacity,
			COALESCE(SUM(COALESCE(cat.sold_quantity, 0)), 0) AS total_tickets_sold,
			COALESCE(SUM(COALESCE(cat.available_quantity, 0)), 0) AS total_tickets_available,
			COALESCE(SUM(COALESCE(rev.gross_cents, 0)), 0) AS gross_cents
		FROM events ev
		LEFT JOIN (
			SELECT
				event_id,
				SUM(sold_quantity) AS sold_quantity,
				SUM(CASE WHEN is_active THEN (total_quantity - sold_quantity - reserved_quantity) ELSE 0 END) AS available_quantity
			FROM ticket_categories
			GROUP BY event_id
		) cat ON cat.event_id = ev.id
		LEFT JOIN (
			SELECT o.event_id, SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'
			GROUP BY o.event_id
		) rev ON rev.event_id = ev.id
	` + whereSQL
	if err := conn.Raw(sumQuery, whereArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		EventID          uuid.UUID            `gorm:"column:event_id"`
		EventName        string               `gorm:"column:event_name"`
		Category         models.EventCategory `gorm:"column:category"`
		OrganizerName    string               `gorm:"column:organizer_name"`
		Status           models.EventStatus   `gorm:"column:status"`
		StartDate        time.Time            `gorm:"column:start_date"`
		EndDate          *time.Time           `gorm:"column:end_date"`
		Location         string               `gorm:"column:location"`
		Capacity         int                  `gorm:"column:capacity"`
		TicketsSold      int64                `gorm:"column:tickets_sold"`
		TicketsAvailable int64                `gorm:"column:tickets_available"`
		CheckedInCount   int64                `gorm:"column:checked_in_count"`
		GrossCents       int64                `gorm:"column:gross_cents"`
	}
	listQuery := `
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			ev.category,
			op.organization_name AS organizer_name,
			ev.status,
			ev.start_date,
			ev.end_date,
			ev.location,
			ev.capacity,
			COALESCE(cat.sold_quantity, 0) AS tickets_sold,
			COALESCE(cat.available_quantity, 0) AS tickets_available,
			COALESCE(chk.checked_in_count, 0) AS checked_in_count,
			COALESCE(rev.gross_cents, 0) AS gross_cents
		FROM events ev
		JOIN organizer_profiles op ON op.id = ev.organizer_id
		LEFT JOIN (
			SELECT
				event_id,
				SUM(sold_quantity) AS sold_quantity,
				SUM(CASE WHEN is_active THEN (total_quantity - sold_quantity - reserved_quantity) ELSE 0 END) AS available_quantity
			FROM ticket_categories
			GROUP BY event_id
		) cat ON cat.event_id = ev.id
		LEFT JOIN (
			SELECT o.event_id, COUNT(*) AS checked_in_count
			FROM tickets t
			JOIN order_items oi ON oi.id = t.order_item_id
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED' AND t.status = 'USED'
			GROUP BY o.event_id
		) chk ON chk.event_id = ev.id
		LEFT JOIN (
			SELECT o.event_id, SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'
			GROUP BY o.event_id
		) rev ON rev.event_id = ev.id
		` + whereSQL + `
		ORDER BY ev.start_date DESC, ev.created_at DESC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, whereArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		endStr := ""
		if r.EndDate != nil {
			endStr = r.EndDate.UTC().Format(time.RFC3339)
		}
		rows = append(rows, map[string]any{
			"event_id":          r.EventID,
			"event_name":        r.EventName,
			"category":          r.Category,
			"organizer_name":    r.OrganizerName,
			"status":            r.Status,
			"start_date":        r.StartDate.UTC().Format(time.RFC3339),
			"end_date":          endStr,
			"location":          r.Location,
			"capacity":          int64(r.Capacity),
			"tickets_sold":      r.TicketsSold,
			"tickets_available": r.TicketsAvailable,
			"checked_in_count":  r.CheckedInCount,
			"gross_revenue":     formatMinorUnits(r.GrossCents),
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "event_name", Label: "Event Name", Type: "text"},
			{Key: "category", Label: "Category", Type: "text"},
			{Key: "organizer_name", Label: "Organizer", Type: "text"},
			{Key: "status", Label: "Status", Type: "text"},
			{Key: "start_date", Label: "Start Date", Type: "datetime"},
			{Key: "location", Label: "Venue", Type: "text"},
			{Key: "capacity", Label: "Capacity", Type: "number"},
			{Key: "tickets_sold", Label: "Sold", Type: "number"},
			{Key: "tickets_available", Label: "Available", Type: "number"},
			{Key: "checked_in_count", Label: "Checked In", Type: "number"},
			{Key: "gross_revenue", Label: "Gross Revenue (ETB)", Type: "currency"},
		},
		Rows:  rows,
		Total: summary.TotalEvents,
		Summary: map[string]any{
			"total_events":            summary.TotalEvents,
			"total_capacity":          summary.TotalCapacity,
			"total_tickets_sold":      summary.TotalTicketsSold,
			"total_tickets_available": summary.TotalTicketsAvailable,
			"gross_revenue_amount":    formatMinorUnits(summary.GrossCents),
		},
	}, nil
}

func (r *GORMReportRepository) runTicketSalesReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	dateArgs := []any{}
	dateClause := appendDateBounds("o.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &dateArgs)

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}

	var summary struct {
		TotalCategories int64 `gorm:"column:total_categories"`
		TotalSold       int64 `gorm:"column:total_sold"`
		TotalAvailable  int64 `gorm:"column:total_available"`
		GrossCents      int64 `gorm:"column:gross_cents"`
	}
	sumQuery := `
		SELECT
			COUNT(*) AS total_categories,
			COALESCE(SUM(COALESCE(sales.period_sold, tc.sold_quantity)), 0) AS total_sold,
			COALESCE(SUM(CASE WHEN tc.is_active THEN (tc.total_quantity - tc.sold_quantity - tc.reserved_quantity) ELSE 0 END), 0) AS total_available,
			COALESCE(SUM(COALESCE(sales.period_gross_cents, 0)), 0) AS gross_cents
		FROM ticket_categories tc
		JOIN events ev ON ev.id = tc.event_id
		LEFT JOIN (
			SELECT
				oi.ticket_category_id,
				SUM(oi.quantity) AS period_sold,
				SUM(ROUND(oi.line_total * 100)::BIGINT) AS period_gross_cents
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED'` + dateClause + `
			GROUP BY oi.ticket_category_id
		) sales ON sales.ticket_category_id = tc.id
		` + whereSQL
	// If no date range filter is applied, period_sold matches live confirmed order sums cleanly.
	sumArgs := append(append([]any{}, dateArgs...), whereArgs...)
	if err := conn.Raw(sumQuery, sumArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		EventID           uuid.UUID `gorm:"column:event_id"`
		EventName         string    `gorm:"column:event_name"`
		CategoryName      string    `gorm:"column:category_name"`
		UnitPriceCents    int64     `gorm:"column:unit_price_cents"`
		Currency          string    `gorm:"column:currency"`
		TotalQuantity     int64     `gorm:"column:total_quantity"`
		SoldQuantity      int64     `gorm:"column:sold_quantity"`
		ReservedQuantity  int64     `gorm:"column:reserved_quantity"`
		AvailableQuantity int64     `gorm:"column:available_quantity"`
		GrossCents        int64     `gorm:"column:gross_cents"`
		IsActive          bool      `gorm:"column:is_active"`
	}
	listQuery := `
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			tc.name AS category_name,
			ROUND(tc.price * 100)::BIGINT AS unit_price_cents,
			tc.currency,
			tc.total_quantity,
			COALESCE(sales.period_sold, 0) AS sold_quantity,
			tc.reserved_quantity,
			CASE WHEN tc.is_active THEN (tc.total_quantity - tc.sold_quantity - tc.reserved_quantity) ELSE 0 END AS available_quantity,
			COALESCE(sales.period_gross_cents, 0) AS gross_cents,
			tc.is_active
		FROM ticket_categories tc
		JOIN events ev ON ev.id = tc.event_id
		LEFT JOIN (
			SELECT
				oi.ticket_category_id,
				SUM(oi.quantity) AS period_sold,
				SUM(ROUND(oi.line_total * 100)::BIGINT) AS period_gross_cents
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED'` + dateClause + `
			GROUP BY oi.ticket_category_id
		) sales ON sales.ticket_category_id = tc.id
		` + whereSQL + `
		ORDER BY gross_cents DESC, ev.name ASC, tc.name ASC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, sumArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	var pageSoldSum int64
	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		pageSoldSum += r.SoldQuantity
		rows = append(rows, map[string]any{
			"event_id":           r.EventID,
			"event_name":         r.EventName,
			"category_name":      r.CategoryName,
			"unit_price":         formatMinorUnits(r.UnitPriceCents),
			"currency":           r.Currency,
			"total_quantity":     r.TotalQuantity,
			"sold_quantity":      r.SoldQuantity,
			"reserved_quantity":  r.ReservedQuantity,
			"available_quantity": r.AvailableQuantity,
			"gross_revenue":      formatMinorUnits(r.GrossCents),
			"is_active":          r.IsActive,
		})
	}
	_ = pageSoldSum

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "event_name", Label: "Event Name", Type: "text"},
			{Key: "category_name", Label: "Ticket Category", Type: "text"},
			{Key: "unit_price", Label: "Unit Price (ETB)", Type: "currency"},
			{Key: "total_quantity", Label: "Total Qty", Type: "number"},
			{Key: "sold_quantity", Label: "Sold Qty", Type: "number"},
			{Key: "reserved_quantity", Label: "Reserved Qty", Type: "number"},
			{Key: "available_quantity", Label: "Available Qty", Type: "number"},
			{Key: "gross_revenue", Label: "Gross Revenue (ETB)", Type: "currency"},
		},
		Rows:  rows,
		Total: summary.TotalCategories,
		Summary: map[string]any{
			"total_categories":     summary.TotalCategories,
			"total_sold":           summary.TotalSold,
			"total_available":      summary.TotalAvailable,
			"gross_revenue_amount": formatMinorUnits(summary.GrossCents),
		},
	}, nil
}

func (r *GORMReportRepository) runTransactionsReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}
	whereSQL += appendDateBounds("o.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &whereArgs)

	var summary struct {
		TotalOrders     int64 `gorm:"column:total_orders"`
		ConfirmedOrders int64 `gorm:"column:confirmed_orders"`
		GrossCents      int64 `gorm:"column:gross_cents"`
		CommissionCents int64 `gorm:"column:commission_cents"`
		NetCents        int64 `gorm:"column:net_cents"`
	}
	sumQuery := `
		SELECT
			COUNT(*) AS total_orders,
			COUNT(*) FILTER (WHERE o.status = 'CONFIRMED') AS confirmed_orders,
			COALESCE(SUM(CASE WHEN o.status = 'CONFIRMED' AND cr.id IS NOT NULL THEN ROUND(cr.gross_amount * 100)::BIGINT ELSE 0 END), 0) AS gross_cents,
			COALESCE(SUM(CASE WHEN o.status = 'CONFIRMED' AND cr.id IS NOT NULL THEN ROUND(cr.commission_amount * 100)::BIGINT ELSE 0 END), 0) AS commission_cents,
			COALESCE(SUM(CASE WHEN o.status = 'CONFIRMED' AND cr.id IS NOT NULL THEN ROUND(cr.organizer_net_amount * 100)::BIGINT ELSE 0 END), 0) AS net_cents
		FROM orders o
		JOIN events ev ON ev.id = o.event_id
		LEFT JOIN commission_records cr ON cr.order_id = o.id
	` + whereSQL
	if err := conn.Raw(sumQuery, whereArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		OrderID           uuid.UUID             `gorm:"column:order_id"`
		OrderNumber       string                `gorm:"column:order_number"`
		PaymentReference  *string               `gorm:"column:payment_reference"`
		ProviderReference *string               `gorm:"column:provider_reference"`
		EventID           uuid.UUID             `gorm:"column:event_id"`
		EventName         string                `gorm:"column:event_name"`
		CategorySummary   string                `gorm:"column:category_summary"`
		CustomerName      string                `gorm:"column:customer_name"`
		OrderStatus       models.OrderStatus    `gorm:"column:order_status"`
		PaymentStatus     *models.PaymentStatus `gorm:"column:payment_status"`
		GrossCents        int64                 `gorm:"column:gross_cents"`
		CommissionCents   int64                 `gorm:"column:commission_cents"`
		NetCents          int64                 `gorm:"column:net_cents"`
		Currency          string                `gorm:"column:currency"`
		CreatedAt         time.Time             `gorm:"column:created_at"`
	}
	listQuery := `
		SELECT
			o.id AS order_id,
			o.order_number,
			lp.payment_reference,
			lp.provider_reference,
			ev.id AS event_id,
			ev.name AS event_name,
			COALESCE(cats.category_summary, '') AS category_summary,
			u.full_name AS customer_name,
			o.status AS order_status,
			lp.status AS payment_status,
			CASE
				WHEN cr.id IS NOT NULL THEN ROUND(cr.gross_amount * 100)::BIGINT
				ELSE ROUND(o.total_amount * 100)::BIGINT
			END AS gross_cents,
			CASE
				WHEN cr.id IS NOT NULL THEN ROUND(cr.commission_amount * 100)::BIGINT
				ELSE 0
			END AS commission_cents,
			CASE
				WHEN cr.id IS NOT NULL THEN ROUND(cr.organizer_net_amount * 100)::BIGINT
				ELSE 0
			END AS net_cents,
			o.currency,
			o.created_at
		FROM orders o
		JOIN events ev ON ev.id = o.event_id
		JOIN users u ON u.id = o.customer_id
		LEFT JOIN commission_records cr ON cr.order_id = o.id AND o.status = 'CONFIRMED'
		LEFT JOIN LATERAL (
			SELECT p.payment_reference, p.provider_reference, p.status
			FROM payments p
			WHERE p.order_id = o.id
			ORDER BY p.created_at DESC, p.id DESC
			LIMIT 1
		) lp ON TRUE
		LEFT JOIN LATERAL (
			SELECT COALESCE(STRING_AGG(DISTINCT tc.name, ', ' ORDER BY tc.name), '') AS category_summary
			FROM order_items oi
			JOIN ticket_categories tc ON tc.id = oi.ticket_category_id
			WHERE oi.order_id = o.id
		) cats ON TRUE
		` + whereSQL + `
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, whereArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		payRef := ""
		if r.PaymentReference != nil {
			payRef = *r.PaymentReference
		}
		provRef := ""
		if r.ProviderReference != nil {
			provRef = *r.ProviderReference
		}
		payStatus := "NONE"
		if r.PaymentStatus != nil {
			payStatus = string(*r.PaymentStatus)
		}
		rows = append(rows, map[string]any{
			"order_id":             r.OrderID,
			"order_number":         r.OrderNumber,
			"payment_reference":    payRef,
			"provider_reference":   provRef,
			"event_id":             r.EventID,
			"event_name":           r.EventName,
			"category_summary":     r.CategorySummary,
			"customer_name":        r.CustomerName,
			"order_status":         r.OrderStatus,
			"payment_status":       payStatus,
			"gross_amount":         formatMinorUnits(r.GrossCents),
			"commission_amount":    formatMinorUnits(r.CommissionCents),
			"organizer_net_amount": formatMinorUnits(r.NetCents),
			"currency":             r.Currency,
			"created_at":           r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "order_number", Label: "Order #", Type: "text"},
			{Key: "payment_reference", Label: "Payment Ref", Type: "text"},
			{Key: "event_name", Label: "Event", Type: "text"},
			{Key: "category_summary", Label: "Categories", Type: "text"},
			{Key: "order_status", Label: "Order Status", Type: "text"},
			{Key: "payment_status", Label: "Payment Status", Type: "text"},
			{Key: "gross_amount", Label: "Gross (ETB)", Type: "currency"},
			{Key: "commission_amount", Label: "Commission (ETB)", Type: "currency"},
			{Key: "organizer_net_amount", Label: "Organizer Net (ETB)", Type: "currency"},
			{Key: "created_at", Label: "Date", Type: "datetime"},
		},
		Rows:  rows,
		Total: summary.TotalOrders,
		Summary: map[string]any{
			"total_orders":               summary.TotalOrders,
			"confirmed_orders":           summary.ConfirmedOrders,
			"gross_sales_amount":         formatMinorUnits(summary.GrossCents),
			"platform_commission_amount": formatMinorUnits(summary.CommissionCents),
			"net_organizer_revenue":      formatMinorUnits(summary.NetCents),
		},
	}, nil
}

func (r *GORMReportRepository) runRevenueReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	dateArgs := []any{}
	dateClause := appendDateBounds("o.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &dateArgs)

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}

	var summary struct {
		TotalEvents     int64 `gorm:"column:total_events"`
		ConfirmedOrders int64 `gorm:"column:confirmed_orders"`
		GrossCents      int64 `gorm:"column:gross_cents"`
		CommissionCents int64 `gorm:"column:commission_cents"`
		NetCents        int64 `gorm:"column:net_cents"`
	}
	sumQuery := `
		WITH ev_rev AS (
			SELECT
				ev.id,
				COALESCE(ord.confirmed_orders, 0) AS confirmed_orders,
				COALESCE(rev.gross_cents, 0) AS gross_cents,
				COALESCE(rev.commission_cents, 0) AS commission_cents,
				COALESCE(rev.net_cents, 0) AS net_cents
			FROM events ev
			LEFT JOIN (
				SELECT
					o.event_id,
					COUNT(*) FILTER (WHERE o.status = 'CONFIRMED') AS confirmed_orders
				FROM orders o
				WHERE 1=1` + dateClause + `
				GROUP BY o.event_id
			) ord ON ord.event_id = ev.id
			LEFT JOIN (
				SELECT
					o.event_id,
					SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
					SUM(ROUND(cr.commission_amount * 100)::BIGINT) AS commission_cents,
					SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT) AS net_cents
				FROM commission_records cr
				JOIN orders o ON o.id = cr.order_id
				WHERE o.status = 'CONFIRMED'` + dateClause + `
				GROUP BY o.event_id
			) rev ON rev.event_id = ev.id
			` + whereSQL + `
		)
		SELECT
			COUNT(*) AS total_events,
			COALESCE(SUM(confirmed_orders), 0) AS confirmed_orders,
			COALESCE(SUM(gross_cents), 0) AS gross_cents,
			COALESCE(SUM(commission_cents), 0) AS commission_cents,
			COALESCE(SUM(net_cents), 0) AS net_cents
		FROM ev_rev
	`
	sumArgs := append(append([]any{}, dateArgs...), dateArgs...)
	sumArgs = append(sumArgs, whereArgs...)
	if err := conn.Raw(sumQuery, sumArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		EventID         uuid.UUID `gorm:"column:event_id"`
		EventName       string    `gorm:"column:event_name"`
		OrganizerName   string    `gorm:"column:organizer_name"`
		ConfirmedOrders int64     `gorm:"column:confirmed_orders"`
		RefundOrders    int64     `gorm:"column:refund_orders"`
		GrossCents      int64     `gorm:"column:gross_cents"`
		CommissionCents int64     `gorm:"column:commission_cents"`
		NetCents        int64     `gorm:"column:net_cents"`
		Currency        string    `gorm:"column:currency"`
	}
	listQuery := `
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			op.organization_name AS organizer_name,
			COALESCE(ord.confirmed_orders, 0) AS confirmed_orders,
			COALESCE(ord.refund_orders, 0) AS refund_orders,
			COALESCE(rev.gross_cents, 0) AS gross_cents,
			COALESCE(rev.commission_cents, 0) AS commission_cents,
			COALESCE(rev.net_cents, 0) AS net_cents,
			COALESCE(rev.currency, 'ETB') AS currency
		FROM events ev
		JOIN organizer_profiles op ON op.id = ev.organizer_id
		LEFT JOIN (
			SELECT
				o.event_id,
				COUNT(*) FILTER (WHERE o.status = 'CONFIRMED') AS confirmed_orders,
				COUNT(*) FILTER (WHERE o.status IN ('REFUND_REQUIRED', 'REFUNDED')) AS refund_orders
			FROM orders o
			WHERE 1=1` + dateClause + `
			GROUP BY o.event_id
		) ord ON ord.event_id = ev.id
		LEFT JOIN (
			SELECT
				o.event_id,
				MAX(cr.currency) AS currency,
				SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
				SUM(ROUND(cr.commission_amount * 100)::BIGINT) AS commission_cents,
				SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT) AS net_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'` + dateClause + `
			GROUP BY o.event_id
		) rev ON rev.event_id = ev.id
		` + whereSQL + `
		ORDER BY gross_cents DESC, ev.name ASC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, sumArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		rows = append(rows, map[string]any{
			"event_id":                    r.EventID,
			"event_name":                  r.EventName,
			"organizer_name":              r.OrganizerName,
			"confirmed_orders":            r.ConfirmedOrders,
			"refunded_or_required_orders": r.RefundOrders,
			"gross_sales":                 formatMinorUnits(r.GrossCents),
			"platform_commission":         formatMinorUnits(r.CommissionCents),
			"organizer_net_revenue":       formatMinorUnits(r.NetCents),
			"currency":                    r.Currency,
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "event_name", Label: "Event Name", Type: "text"},
			{Key: "organizer_name", Label: "Organizer", Type: "text"},
			{Key: "confirmed_orders", Label: "Confirmed Orders", Type: "number"},
			{Key: "refunded_or_required_orders", Label: "Refund Queue/Settled", Type: "number"},
			{Key: "gross_sales", Label: "Gross Sales (ETB)", Type: "currency"},
			{Key: "platform_commission", Label: "Commission (ETB)", Type: "currency"},
			{Key: "organizer_net_revenue", Label: "Net Revenue (ETB)", Type: "currency"},
		},
		Rows:  rows,
		Total: summary.TotalEvents,
		Summary: map[string]any{
			"total_events":               summary.TotalEvents,
			"confirmed_orders":           summary.ConfirmedOrders,
			"gross_sales_amount":         formatMinorUnits(summary.GrossCents),
			"platform_commission_amount": formatMinorUnits(summary.CommissionCents),
			"net_organizer_revenue":      formatMinorUnits(summary.NetCents),
		},
	}, nil
}

func (r *GORMReportRepository) runCommissionsReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}
	whereSQL += appendDateBounds("cr.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &whereArgs)

	var summary struct {
		TotalRecords    int64 `gorm:"column:total_records"`
		GrossCents      int64 `gorm:"column:gross_cents"`
		CommissionCents int64 `gorm:"column:commission_cents"`
		NetCents        int64 `gorm:"column:net_cents"`
	}
	sumQuery := `
		SELECT
			COUNT(*) AS total_records,
			COALESCE(SUM(ROUND(cr.gross_amount * 100)::BIGINT), 0) AS gross_cents,
			COALESCE(SUM(ROUND(cr.commission_amount * 100)::BIGINT), 0) AS commission_cents,
			COALESCE(SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT), 0) AS net_cents
		FROM commission_records cr
		JOIN orders o ON o.id = cr.order_id
		JOIN events ev ON ev.id = o.event_id
	` + whereSQL
	if err := conn.Raw(sumQuery, whereArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		CommissionRecordID uuid.UUID                  `gorm:"column:commission_record_id"`
		OrderNumber        string                     `gorm:"column:order_number"`
		EventName          string                     `gorm:"column:event_name"`
		OrganizerName      string                     `gorm:"column:organizer_name"`
		ScopeType          models.CommissionScopeType `gorm:"column:scope_type"`
		CommissionRate     string                     `gorm:"column:commission_rate"`
		GrossCents         int64                      `gorm:"column:gross_cents"`
		CommissionCents    int64                      `gorm:"column:commission_cents"`
		NetCents           int64                      `gorm:"column:net_cents"`
		Currency           string                     `gorm:"column:currency"`
		CreatedAt          time.Time                  `gorm:"column:created_at"`
	}
	listQuery := `
		SELECT
			cr.id AS commission_record_id,
			o.order_number,
			ev.name AS event_name,
			op.organization_name AS organizer_name,
			rl.scope_type,
			TO_CHAR(cr.commission_rate, 'FM990.00') AS commission_rate,
			ROUND(cr.gross_amount * 100)::BIGINT AS gross_cents,
			ROUND(cr.commission_amount * 100)::BIGINT AS commission_cents,
			ROUND(cr.organizer_net_amount * 100)::BIGINT AS net_cents,
			cr.currency,
			cr.created_at
		FROM commission_records cr
		JOIN orders o ON o.id = cr.order_id
		JOIN events ev ON ev.id = o.event_id
		JOIN organizer_profiles op ON op.id = ev.organizer_id
		JOIN commission_rules rl ON rl.id = cr.commission_rule_id
		` + whereSQL + `
		ORDER BY cr.created_at DESC, cr.id DESC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, whereArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		rows = append(rows, map[string]any{
			"commission_record_id": r.CommissionRecordID,
			"order_number":         r.OrderNumber,
			"event_name":           r.EventName,
			"organizer_name":       r.OrganizerName,
			"scope_type":           r.ScopeType,
			"commission_rate":      r.CommissionRate,
			"gross_amount":         formatMinorUnits(r.GrossCents),
			"commission_amount":    formatMinorUnits(r.CommissionCents),
			"organizer_net_amount": formatMinorUnits(r.NetCents),
			"currency":             r.Currency,
			"created_at":           r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "order_number", Label: "Order #", Type: "text"},
			{Key: "event_name", Label: "Event", Type: "text"},
			{Key: "organizer_name", Label: "Organizer", Type: "text"},
			{Key: "scope_type", Label: "Rule Scope", Type: "text"},
			{Key: "commission_rate", Label: "Rate (%)", Type: "percent"},
			{Key: "gross_amount", Label: "Gross (ETB)", Type: "currency"},
			{Key: "commission_amount", Label: "Commission (ETB)", Type: "currency"},
			{Key: "organizer_net_amount", Label: "Organizer Net (ETB)", Type: "currency"},
			{Key: "created_at", Label: "Recorded At", Type: "datetime"},
		},
		Rows:  rows,
		Total: summary.TotalRecords,
		Summary: map[string]any{
			"total_records":        summary.TotalRecords,
			"gross_amount":         formatMinorUnits(summary.GrossCents),
			"commission_amount":    formatMinorUnits(summary.CommissionCents),
			"organizer_net_amount": formatMinorUnits(summary.NetCents),
		},
	}, nil
}

func (r *GORMReportRepository) runTicketAvailabilityReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}
	whereSQL += appendDateBounds("ev.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &whereArgs)

	var summary struct {
		TotalRows      int64 `gorm:"column:total_rows"`
		TotalAllocated int64 `gorm:"column:total_allocated"`
		TotalSold      int64 `gorm:"column:total_sold"`
		TotalReserved  int64 `gorm:"column:total_reserved"`
		TotalAvailable int64 `gorm:"column:total_available"`
	}
	sumQuery := `
		SELECT
			COUNT(*) AS total_rows,
			COALESCE(SUM(tc.total_quantity), 0) AS total_allocated,
			COALESCE(SUM(tc.sold_quantity), 0) AS total_sold,
			COALESCE(SUM(tc.reserved_quantity), 0) AS total_reserved,
			COALESCE(SUM(CASE WHEN tc.is_active THEN (tc.total_quantity - tc.sold_quantity - tc.reserved_quantity) ELSE 0 END), 0) AS total_available
		FROM ticket_categories tc
		JOIN events ev ON ev.id = tc.event_id
	` + whereSQL
	if err := conn.Raw(sumQuery, whereArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		EventID           uuid.UUID          `gorm:"column:event_id"`
		EventName         string             `gorm:"column:event_name"`
		Status            models.EventStatus `gorm:"column:status"`
		CategoryName      string             `gorm:"column:category_name"`
		UnitPriceCents    int64              `gorm:"column:unit_price_cents"`
		TotalQuantity     int64              `gorm:"column:total_quantity"`
		SoldQuantity      int64              `gorm:"column:sold_quantity"`
		ReservedQuantity  int64              `gorm:"column:reserved_quantity"`
		AvailableQuantity int64              `gorm:"column:available_quantity"`
		IsActive          bool               `gorm:"column:is_active"`
	}
	listQuery := `
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			ev.status,
			tc.name AS category_name,
			ROUND(tc.price * 100)::BIGINT AS unit_price_cents,
			tc.total_quantity,
			tc.sold_quantity,
			tc.reserved_quantity,
			CASE WHEN tc.is_active THEN (tc.total_quantity - tc.sold_quantity - tc.reserved_quantity) ELSE 0 END AS available_quantity,
			tc.is_active
		FROM ticket_categories tc
		JOIN events ev ON ev.id = tc.event_id
		` + whereSQL + `
		ORDER BY ev.start_date DESC, ev.name ASC, tc.name ASC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, whereArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		rows = append(rows, map[string]any{
			"event_id":           r.EventID,
			"event_name":         r.EventName,
			"status":             r.Status,
			"category_name":      r.CategoryName,
			"unit_price":         formatMinorUnits(r.UnitPriceCents),
			"total_quantity":     r.TotalQuantity,
			"sold_quantity":      r.SoldQuantity,
			"reserved_quantity":  r.ReservedQuantity,
			"available_quantity": r.AvailableQuantity,
			"sell_through_rate":  formatPercentBasisPoints(r.SoldQuantity, r.TotalQuantity),
			"is_active":          r.IsActive,
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "event_name", Label: "Event Name", Type: "text"},
			{Key: "status", Label: "Event Status", Type: "text"},
			{Key: "category_name", Label: "Ticket Category", Type: "text"},
			{Key: "unit_price", Label: "Unit Price (ETB)", Type: "currency"},
			{Key: "total_quantity", Label: "Total Qty", Type: "number"},
			{Key: "sold_quantity", Label: "Sold Qty", Type: "number"},
			{Key: "reserved_quantity", Label: "Reserved Qty", Type: "number"},
			{Key: "available_quantity", Label: "Available Qty", Type: "number"},
			{Key: "sell_through_rate", Label: "Sell-Through (%)", Type: "percent"},
		},
		Rows:  rows,
		Total: summary.TotalRows,
		Summary: map[string]any{
			"total_capacity_allocated": summary.TotalAllocated,
			"total_sold":               summary.TotalSold,
			"total_reserved":           summary.TotalReserved,
			"total_available":          summary.TotalAvailable,
		},
	}, nil
}

func (r *GORMReportRepository) runEventPerformanceReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error) {
	conn := r.conn(ctx)
	_, limit, offset, err := sanitizeReportPaging(filter.Page, filter.Limit)
	if err != nil {
		return nil, err
	}

	whereSQL := "WHERE 1=1"
	whereArgs := []any{}
	if filter.OrganizerID != nil {
		whereSQL += " AND ev.organizer_id = ?"
		whereArgs = append(whereArgs, *filter.OrganizerID)
	}
	if filter.EventID != nil {
		whereSQL += " AND ev.id = ?"
		whereArgs = append(whereArgs, *filter.EventID)
	}
	whereSQL += appendDateBounds("ev.created_at", AnalyticsDateFilter{From: filter.From, To: filter.To}, &whereArgs)

	var summary struct {
		TotalEvents    int64 `gorm:"column:total_events"`
		TotalSold      int64 `gorm:"column:total_sold"`
		TotalCheckedIn int64 `gorm:"column:total_checked_in"`
		GrossCents     int64 `gorm:"column:gross_cents"`
		NetCents       int64 `gorm:"column:net_cents"`
	}
	sumQuery := `
		SELECT
			COUNT(*) AS total_events,
			COALESCE(SUM(COALESCE(cat.sold_quantity, 0)), 0) AS total_sold,
			COALESCE(SUM(COALESCE(chk.checked_in_count, 0)), 0) AS total_checked_in,
			COALESCE(SUM(COALESCE(rev.gross_cents, 0)), 0) AS gross_cents,
			COALESCE(SUM(COALESCE(rev.net_cents, 0)), 0) AS net_cents
		FROM events ev
		LEFT JOIN (
			SELECT event_id, SUM(sold_quantity) AS sold_quantity
			FROM ticket_categories
			GROUP BY event_id
		) cat ON cat.event_id = ev.id
		LEFT JOIN (
			SELECT o.event_id, COUNT(*) AS checked_in_count
			FROM tickets t
			JOIN order_items oi ON oi.id = t.order_item_id
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED' AND t.status = 'USED'
			GROUP BY o.event_id
		) chk ON chk.event_id = ev.id
		LEFT JOIN (
			SELECT
				o.event_id,
				SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
				SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT) AS net_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'
			GROUP BY o.event_id
		) rev ON rev.event_id = ev.id
	` + whereSQL
	if err := conn.Raw(sumQuery, whereArgs...).Scan(&summary).Error; err != nil {
		return nil, err
	}

	var rowsData []struct {
		EventID           uuid.UUID          `gorm:"column:event_id"`
		EventName         string             `gorm:"column:event_name"`
		Location          string             `gorm:"column:location"`
		StartDate         time.Time          `gorm:"column:start_date"`
		Status            models.EventStatus `gorm:"column:status"`
		Capacity          int                `gorm:"column:capacity"`
		AllocatedQuantity int64              `gorm:"column:allocated_quantity"`
		SoldQuantity      int64              `gorm:"column:sold_quantity"`
		AvailableQuantity int64              `gorm:"column:available_quantity"`
		CheckedInCount    int64              `gorm:"column:checked_in_count"`
		GrossCents        int64              `gorm:"column:gross_cents"`
		NetCents          int64              `gorm:"column:net_cents"`
	}
	listQuery := `
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			ev.location,
			ev.start_date,
			ev.status,
			ev.capacity,
			COALESCE(cat.allocated_quantity, 0) AS allocated_quantity,
			COALESCE(cat.sold_quantity, 0) AS sold_quantity,
			COALESCE(cat.available_quantity, 0) AS available_quantity,
			COALESCE(chk.checked_in_count, 0) AS checked_in_count,
			COALESCE(rev.gross_cents, 0) AS gross_cents,
			COALESCE(rev.net_cents, 0) AS net_cents
		FROM events ev
		LEFT JOIN (
			SELECT
				event_id,
				SUM(total_quantity) AS allocated_quantity,
				SUM(sold_quantity) AS sold_quantity,
				SUM(CASE WHEN is_active THEN (total_quantity - sold_quantity - reserved_quantity) ELSE 0 END) AS available_quantity
			FROM ticket_categories
			GROUP BY event_id
		) cat ON cat.event_id = ev.id
		LEFT JOIN (
			SELECT o.event_id, COUNT(*) AS checked_in_count
			FROM tickets t
			JOIN order_items oi ON oi.id = t.order_item_id
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED' AND t.status = 'USED'
			GROUP BY o.event_id
		) chk ON chk.event_id = ev.id
		LEFT JOIN (
			SELECT
				o.event_id,
				SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
				SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT) AS net_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'
			GROUP BY o.event_id
		) rev ON rev.event_id = ev.id
		` + whereSQL + `
		ORDER BY gross_cents DESC, sold_quantity DESC, ev.start_date DESC
		LIMIT ? OFFSET ?
	`
	if err := conn.Raw(listQuery, append(append([]any{}, whereArgs...), limit, offset)...).Scan(&rowsData).Error; err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(rowsData))
	for _, r := range rowsData {
		rows = append(rows, map[string]any{
			"event_id":              r.EventID,
			"event_name":            r.EventName,
			"location":              r.Location,
			"start_date":            r.StartDate.UTC().Format(time.RFC3339),
			"status":                r.Status,
			"capacity":              int64(r.Capacity),
			"allocated_quantity":    r.AllocatedQuantity,
			"sold_quantity":         r.SoldQuantity,
			"available_quantity":    r.AvailableQuantity,
			"checked_in_count":      r.CheckedInCount,
			"attendance_rate":       formatPercentBasisPoints(r.CheckedInCount, r.SoldQuantity),
			"gross_revenue":         formatMinorUnits(r.GrossCents),
			"organizer_net_revenue": formatMinorUnits(r.NetCents),
		})
	}

	return &ReportDataset{
		Columns: []ReportColumnSpec{
			{Key: "event_name", Label: "Event Name", Type: "text"},
			{Key: "location", Label: "Venue", Type: "text"},
			{Key: "start_date", Label: "Start Date", Type: "datetime"},
			{Key: "status", Label: "Status", Type: "text"},
			{Key: "capacity", Label: "Capacity", Type: "number"},
			{Key: "sold_quantity", Label: "Sold", Type: "number"},
			{Key: "checked_in_count", Label: "Checked In", Type: "number"},
			{Key: "attendance_rate", Label: "Attendance (%)", Type: "percent"},
			{Key: "gross_revenue", Label: "Gross (ETB)", Type: "currency"},
			{Key: "organizer_net_revenue", Label: "Net (ETB)", Type: "currency"},
		},
		Rows:  rows,
		Total: summary.TotalEvents,
		Summary: map[string]any{
			"total_events":          summary.TotalEvents,
			"total_sold":            summary.TotalSold,
			"total_checked_in":      summary.TotalCheckedIn,
			"gross_revenue_amount":  formatMinorUnits(summary.GrossCents),
			"net_organizer_revenue": formatMinorUnits(summary.NetCents),
		},
	}, nil
}

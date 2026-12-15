package repositories

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/models"
)

type GORMAnalyticsRepository struct {
	db *gorm.DB
}

func NewAnalyticsRepository(db *gorm.DB) *GORMAnalyticsRepository {
	return &GORMAnalyticsRepository{db: db}
}

func (r *GORMAnalyticsRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func appendDateBounds(col string, filter AnalyticsDateFilter, args *[]any) string {
	var parts []string
	if filter.From != nil {
		parts = append(parts, col+" >= ?")
		*args = append(*args, *filter.From)
	}
	if filter.To != nil {
		parts = append(parts, col+" <= ?")
		*args = append(*args, *filter.To)
	}
	if len(parts) == 0 {
		return ""
	}
	return " AND " + strings.Join(parts, " AND ")
}

func (r *GORMAnalyticsRepository) GetOrganizerDashboardData(
	ctx context.Context,
	organizerID uuid.UUID,
	filter AnalyticsDateFilter,
) (*OrganizerDashboardSnapshot, error) {
	conn := r.conn(ctx)
	snap := &OrganizerDashboardSnapshot{}

	// 1. Live event counts for organizer
	var evCounts struct {
		Total            int64 `gorm:"column:total"`
		Draft            int64 `gorm:"column:draft"`
		PendingReview    int64 `gorm:"column:pending_review"`
		ChangesRequested int64 `gorm:"column:changes_requested"`
		Approved         int64 `gorm:"column:approved"`
		Rejected         int64 `gorm:"column:rejected"`
		Suspended        int64 `gorm:"column:suspended"`
	}
	if err := conn.Raw(`
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE status = 'DRAFT') AS draft,
			COUNT(*) FILTER (WHERE status = 'PENDING_REVIEW') AS pending_review,
			COUNT(*) FILTER (WHERE status = 'CHANGES_REQUESTED') AS changes_requested,
			COUNT(*) FILTER (WHERE status = 'APPROVED') AS approved,
			COUNT(*) FILTER (WHERE status = 'REJECTED') AS rejected,
			COUNT(*) FILTER (WHERE status = 'SUSPENDED') AS suspended
		FROM events
		WHERE organizer_id = ?
	`, organizerID).Scan(&evCounts).Error; err != nil {
		return nil, err
	}
	snap.TotalEvents = evCounts.Total
	snap.DraftEvents = evCounts.Draft
	snap.PendingReviewEvents = evCounts.PendingReview
	snap.ChangesRequestedEvents = evCounts.ChangesRequested
	snap.ApprovedEvents = evCounts.Approved
	snap.RejectedEvents = evCounts.Rejected
	snap.SuspendedEvents = evCounts.Suspended

	// 2. Live ticket availability / sold / reserved across organizer events
	var tixInv struct {
		TotalSold      int64 `gorm:"column:total_sold"`
		TotalReserved  int64 `gorm:"column:total_reserved"`
		TotalAvailable int64 `gorm:"column:total_available"`
	}
	if err := conn.Raw(`
		SELECT
			COALESCE(SUM(tc.sold_quantity), 0) AS total_sold,
			COALESCE(SUM(tc.reserved_quantity), 0) AS total_reserved,
			COALESCE(SUM(CASE WHEN tc.is_active THEN (tc.total_quantity - tc.sold_quantity - tc.reserved_quantity) ELSE 0 END), 0) AS total_available
		FROM ticket_categories tc
		JOIN events ev ON ev.id = tc.event_id
		WHERE ev.organizer_id = ?
	`, organizerID).Scan(&tixInv).Error; err != nil {
		return nil, err
	}
	snap.TotalSold = tixInv.TotalSold
	snap.TotalReserved = tixInv.TotalReserved
	snap.TotalAvailable = tixInv.TotalAvailable

	// 3. Live checked-in ticket count
	if err := conn.Raw(`
		SELECT COUNT(*)
		FROM tickets t
		JOIN order_items oi ON oi.id = t.order_item_id
		JOIN orders o ON o.id = oi.order_id
		JOIN events ev ON ev.id = o.event_id
		WHERE ev.organizer_id = ?
		  AND o.status = 'CONFIRMED'
		  AND t.status = 'USED'
	`, organizerID).Scan(&snap.TotalCheckedIn).Error; err != nil {
		return nil, err
	}

	// 4. Transactional financials within [from, to]
	finArgs := []any{organizerID}
	finDateSQL := appendDateBounds("o.created_at", filter, &finArgs)
	var fin struct {
		SuccessfulTransactions int64 `gorm:"column:successful_transactions"`
		GrossCents             int64 `gorm:"column:gross_cents"`
		CommissionCents        int64 `gorm:"column:commission_cents"`
		NetCents               int64 `gorm:"column:net_cents"`
	}
	if err := conn.Raw(`
		SELECT
			COUNT(*) AS successful_transactions,
			COALESCE(SUM(ROUND(cr.gross_amount * 100)::BIGINT), 0) AS gross_cents,
			COALESCE(SUM(ROUND(cr.commission_amount * 100)::BIGINT), 0) AS commission_cents,
			COALESCE(SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT), 0) AS net_cents
		FROM commission_records cr
		JOIN orders o ON o.id = cr.order_id
		JOIN events ev ON ev.id = o.event_id
		WHERE ev.organizer_id = ?
		  AND o.status = 'CONFIRMED'
	`+finDateSQL, finArgs...).Scan(&fin).Error; err != nil {
		return nil, err
	}
	snap.SuccessfulTransactions = fin.SuccessfulTransactions
	snap.GrossSalesCents = fin.GrossCents
	snap.CommissionCents = fin.CommissionCents
	snap.NetRevenueCents = fin.NetCents

	// 5. Sales by ticket category within [from, to]
	catArgs := []any{organizerID}
	catDateSQL := appendDateBounds("o.created_at", filter, &catArgs)
	var catRows []struct {
		CategoryName string `gorm:"column:category_name"`
		TicketsSold  int64  `gorm:"column:tickets_sold"`
		GrossCents   int64  `gorm:"column:gross_cents"`
	}
	if err := conn.Raw(`
		SELECT
			tc.name AS category_name,
			COALESCE(SUM(oi.quantity), 0) AS tickets_sold,
			COALESCE(SUM(ROUND(oi.line_total * 100)::BIGINT), 0) AS gross_cents
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN events ev ON ev.id = o.event_id
		JOIN ticket_categories tc ON tc.id = oi.ticket_category_id
		WHERE ev.organizer_id = ?
		  AND o.status = 'CONFIRMED'
	`+catDateSQL+`
		GROUP BY tc.name
		ORDER BY gross_cents DESC, tc.name ASC
	`, catArgs...).Scan(&catRows).Error; err != nil {
		return nil, err
	}
	for _, r := range catRows {
		snap.SalesByCategory = append(snap.SalesByCategory, CategorySalesRecord{
			CategoryName: r.CategoryName,
			TicketsSold:  r.TicketsSold,
			GrossCents:   r.GrossCents,
		})
	}

	// 6. Event performance summary (pre-aggregated joins avoid row multiplication)
	perfArgs := []any{}
	perfDateSQL := appendDateBounds("o.created_at", filter, &perfArgs)
	perfArgs = append(perfArgs, organizerID)
	var perfRows []struct {
		EventID           uuid.UUID          `gorm:"column:event_id"`
		EventName         string             `gorm:"column:event_name"`
		Status            models.EventStatus `gorm:"column:status"`
		Capacity          int                `gorm:"column:capacity"`
		SoldQuantity      int64              `gorm:"column:sold_quantity"`
		CheckedInQuantity int64              `gorm:"column:checked_in_quantity"`
		AvailableQuantity int64              `gorm:"column:available_quantity"`
		NetRevenueCents   int64              `gorm:"column:net_revenue_cents"`
	}
	if err := conn.Raw(`
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			ev.status,
			ev.capacity,
			COALESCE(cat.sold_quantity, 0) AS sold_quantity,
			COALESCE(chk.checked_in_quantity, 0) AS checked_in_quantity,
			COALESCE(cat.available_quantity, 0) AS available_quantity,
			COALESCE(rev.net_revenue_cents, 0) AS net_revenue_cents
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
			SELECT
				o.event_id,
				COUNT(*) AS checked_in_quantity
			FROM tickets t
			JOIN order_items oi ON oi.id = t.order_item_id
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED' AND t.status = 'USED'
			GROUP BY o.event_id
		) chk ON chk.event_id = ev.id
		LEFT JOIN (
			SELECT
				o.event_id,
				SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT) AS net_revenue_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'`+perfDateSQL+`
			GROUP BY o.event_id
		) rev ON rev.event_id = ev.id
		WHERE ev.organizer_id = ?
		ORDER BY net_revenue_cents DESC, ev.start_date DESC
		LIMIT 20
	`, perfArgs...).Scan(&perfRows).Error; err != nil {
		return nil, err
	}
	for _, r := range perfRows {
		snap.EventPerformance = append(snap.EventPerformance, OrganizerEventPerformanceRecord{
			EventID:           r.EventID,
			EventName:         r.EventName,
			Status:            r.Status,
			Capacity:          r.Capacity,
			SoldQuantity:      r.SoldQuantity,
			CheckedInQuantity: r.CheckedInQuantity,
			AvailableQuantity: r.AvailableQuantity,
			NetRevenueCents:   r.NetRevenueCents,
		})
	}

	// 7. Recent transactions within [from, to]
	recentArgs := []any{organizerID}
	recentDateSQL := appendDateBounds("o.created_at", filter, &recentArgs)
	var recentRows []struct {
		OrderID          uuid.UUID          `gorm:"column:order_id"`
		OrderNumber      string             `gorm:"column:order_number"`
		PaymentReference *string            `gorm:"column:payment_reference"`
		EventID          uuid.UUID          `gorm:"column:event_id"`
		EventName        string             `gorm:"column:event_name"`
		CategorySummary  string             `gorm:"column:category_summary"`
		Status           models.OrderStatus `gorm:"column:status"`
		GrossCents       int64              `gorm:"column:gross_cents"`
		CommissionCents  int64              `gorm:"column:commission_cents"`
		NetCents         int64              `gorm:"column:net_cents"`
		CreatedAt        time.Time          `gorm:"column:created_at"`
	}
	if err := conn.Raw(`
		SELECT
			o.id AS order_id,
			o.order_number,
			lp.payment_reference,
			ev.id AS event_id,
			ev.name AS event_name,
			COALESCE(cats.category_summary, '') AS category_summary,
			o.status,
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
			o.created_at
		FROM orders o
		JOIN events ev ON ev.id = o.event_id
		LEFT JOIN commission_records cr ON cr.order_id = o.id AND o.status = 'CONFIRMED'
		LEFT JOIN LATERAL (
			SELECT p.payment_reference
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
		WHERE ev.organizer_id = ?
	`+recentDateSQL+`
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT 10
	`, recentArgs...).Scan(&recentRows).Error; err != nil {
		return nil, err
	}
	for _, r := range recentRows {
		snap.RecentTransactions = append(snap.RecentTransactions, OrganizerRecentTransactionRecord{
			OrderID:          r.OrderID,
			OrderNumber:      r.OrderNumber,
			PaymentReference: r.PaymentReference,
			EventID:          r.EventID,
			EventName:        r.EventName,
			CategorySummary:  r.CategorySummary,
			Status:           r.Status,
			GrossCents:       r.GrossCents,
			CommissionCents:  r.CommissionCents,
			NetCents:         r.NetCents,
			CreatedAt:        r.CreatedAt,
		})
	}

	return snap, nil
}

func (r *GORMAnalyticsRepository) GetAdminDashboardData(
	ctx context.Context,
	filter AnalyticsDateFilter,
) (*AdminDashboardSnapshot, error) {
	conn := r.conn(ctx)
	snap := &AdminDashboardSnapshot{}

	// 1. Live organizer counts
	var orgCounts struct {
		Total    int64 `gorm:"column:total"`
		Approved int64 `gorm:"column:approved"`
		Pending  int64 `gorm:"column:pending"`
		Rejected int64 `gorm:"column:rejected"`
	}
	if err := conn.Raw(`
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE approval_status = 'APPROVED') AS approved,
			COUNT(*) FILTER (WHERE approval_status = 'PENDING') AS pending,
			COUNT(*) FILTER (WHERE approval_status = 'REJECTED') AS rejected
		FROM organizer_profiles
	`).Scan(&orgCounts).Error; err != nil {
		return nil, err
	}
	snap.TotalOrganizers = orgCounts.Total
	snap.ApprovedOrganizers = orgCounts.Approved
	snap.PendingOrganizers = orgCounts.Pending
	snap.RejectedOrganizers = orgCounts.Rejected

	// 2. Live event counts
	var evCounts struct {
		Total            int64 `gorm:"column:total"`
		Draft            int64 `gorm:"column:draft"`
		PendingReview    int64 `gorm:"column:pending_review"`
		ChangesRequested int64 `gorm:"column:changes_requested"`
		Approved         int64 `gorm:"column:approved"`
		Rejected         int64 `gorm:"column:rejected"`
		Suspended        int64 `gorm:"column:suspended"`
	}
	if err := conn.Raw(`
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE status = 'DRAFT') AS draft,
			COUNT(*) FILTER (WHERE status = 'PENDING_REVIEW') AS pending_review,
			COUNT(*) FILTER (WHERE status = 'CHANGES_REQUESTED') AS changes_requested,
			COUNT(*) FILTER (WHERE status = 'APPROVED') AS approved,
			COUNT(*) FILTER (WHERE status = 'REJECTED') AS rejected,
			COUNT(*) FILTER (WHERE status = 'SUSPENDED') AS suspended
		FROM events
	`).Scan(&evCounts).Error; err != nil {
		return nil, err
	}
	snap.TotalEvents = evCounts.Total
	snap.DraftEvents = evCounts.Draft
	snap.PendingReviewEvents = evCounts.PendingReview
	snap.ChangesRequestedEvents = evCounts.ChangesRequested
	snap.ApprovedEvents = evCounts.Approved
	snap.RejectedEvents = evCounts.Rejected
	snap.SuspendedEvents = evCounts.Suspended

	// 3. Customers & tickets snapshot
	var custCounts struct {
		Total  int64 `gorm:"column:total"`
		Active int64 `gorm:"column:active"`
	}
	if err := conn.Raw(`
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE is_active = TRUE) AS active
		FROM users
		WHERE role = 'CUSTOMER'
	`).Scan(&custCounts).Error; err != nil {
		return nil, err
	}
	snap.TotalCustomers = custCounts.Total
	snap.ActiveCustomers = custCounts.Active

	if err := conn.Raw(`SELECT COALESCE(SUM(sold_quantity), 0) FROM ticket_categories`).Scan(&snap.TotalTicketsSold).Error; err != nil {
		return nil, err
	}
	if err := conn.Raw(`SELECT COUNT(*) FROM tickets WHERE status = 'USED'`).Scan(&snap.TotalTicketsUsed).Error; err != nil {
		return nil, err
	}

	// 4. Payment attempt counts within [from, to]
	payArgs := []any{}
	payDateSQL := appendDateBounds("created_at", filter, &payArgs)
	var payCounts struct {
		Successful       int64 `gorm:"column:successful"`
		Failed           int64 `gorm:"column:failed"`
		PendingOrUnknown int64 `gorm:"column:pending_or_unknown"`
	}
	if err := conn.Raw(`
		SELECT
			COUNT(*) FILTER (WHERE status = 'SUCCESS') AS successful,
			COUNT(*) FILTER (WHERE status IN ('FAILED', 'CANCELLED')) AS failed,
			COUNT(*) FILTER (WHERE status IN ('INITIATING', 'PENDING', 'INITIATION_UNKNOWN')) AS pending_or_unknown
		FROM payments
		WHERE 1=1
	`+payDateSQL, payArgs...).Scan(&payCounts).Error; err != nil {
		return nil, err
	}
	snap.SuccessfulPayments = payCounts.Successful
	snap.FailedPayments = payCounts.Failed
	snap.PendingOrUnknownPayments = payCounts.PendingOrUnknown

	refArgs := []any{}
	refDateSQL := appendDateBounds("created_at", filter, &refArgs)
	if err := conn.Raw(`
		SELECT COUNT(*)
		FROM orders
		WHERE status = 'REFUND_REQUIRED'
	`+refDateSQL, refArgs...).Scan(&snap.RefundRequiredOrders).Error; err != nil {
		return nil, err
	}

	// 5. Confirmed platform volume & commission totals within [from, to]
	finArgs := []any{}
	finDateSQL := appendDateBounds("o.created_at", filter, &finArgs)
	var fin struct {
		GrossCents      int64 `gorm:"column:gross_cents"`
		CommissionCents int64 `gorm:"column:commission_cents"`
		NetCents        int64 `gorm:"column:net_cents"`
	}
	if err := conn.Raw(`
		SELECT
			COALESCE(SUM(ROUND(cr.gross_amount * 100)::BIGINT), 0) AS gross_cents,
			COALESCE(SUM(ROUND(cr.commission_amount * 100)::BIGINT), 0) AS commission_cents,
			COALESCE(SUM(ROUND(cr.organizer_net_amount * 100)::BIGINT), 0) AS net_cents
		FROM commission_records cr
		JOIN orders o ON o.id = cr.order_id
		WHERE o.status = 'CONFIRMED'
	`+finDateSQL, finArgs...).Scan(&fin).Error; err != nil {
		return nil, err
	}
	snap.GrossTransactionVolumeCents = fin.GrossCents
	snap.PlatformCommissionCents = fin.CommissionCents
	snap.NetPayoutLiabilityCents = fin.NetCents

	// 6. Daily UTC trend series within [from, to]
	seriesArgs := []any{}
	seriesDateSQL := appendDateBounds("o.created_at", filter, &seriesArgs)
	var seriesRows []struct {
		Day             string `gorm:"column:day"`
		GrossCents      int64  `gorm:"column:gross_cents"`
		CommissionCents int64  `gorm:"column:commission_cents"`
		SuccessfulCount int64  `gorm:"column:successful_count"`
	}
	if err := conn.Raw(`
		SELECT
			TO_CHAR(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') AS day,
			COALESCE(SUM(ROUND(cr.gross_amount * 100)::BIGINT), 0) AS gross_cents,
			COALESCE(SUM(ROUND(cr.commission_amount * 100)::BIGINT), 0) AS commission_cents,
			COUNT(*) AS successful_count
		FROM commission_records cr
		JOIN orders o ON o.id = cr.order_id
		WHERE o.status = 'CONFIRMED'
	`+seriesDateSQL+`
		GROUP BY day
		ORDER BY day ASC
	`, seriesArgs...).Scan(&seriesRows).Error; err != nil {
		return nil, err
	}
	for _, r := range seriesRows {
		snap.VolumeSeries = append(snap.VolumeSeries, VolumeSeriesRecord{
			Date:            r.Day,
			GrossCents:      r.GrossCents,
			CommissionCents: r.CommissionCents,
			SuccessfulCount: r.SuccessfulCount,
		})
	}

	// 7. Top organizers within [from, to]
	topOrgArgs := []any{}
	topOrgDateSQL := appendDateBounds("o.created_at", filter, &topOrgArgs)
	var topOrgRows []struct {
		OrganizerID      uuid.UUID `gorm:"column:organizer_id"`
		OrganizationName string    `gorm:"column:organization_name"`
		ApprovedEvents   int64     `gorm:"column:approved_events"`
		TicketsSold      int64     `gorm:"column:tickets_sold"`
		GrossCents       int64     `gorm:"column:gross_cents"`
		CommissionCents  int64     `gorm:"column:commission_cents"`
	}
	if err := conn.Raw(`
		SELECT
			op.id AS organizer_id,
			op.organization_name,
			COALESCE(ev_agg.approved_events, 0) AS approved_events,
			COALESCE(tix_agg.tickets_sold, 0) AS tickets_sold,
			COALESCE(rev_agg.gross_cents, 0) AS gross_cents,
			COALESCE(rev_agg.commission_cents, 0) AS commission_cents
		FROM organizer_profiles op
		LEFT JOIN (
			SELECT organizer_id, COUNT(*) FILTER (WHERE status = 'APPROVED') AS approved_events
			FROM events
			GROUP BY organizer_id
		) ev_agg ON ev_agg.organizer_id = op.id
		LEFT JOIN (
			SELECT ev.organizer_id, COALESCE(SUM(oi.quantity), 0) AS tickets_sold
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			JOIN events ev ON ev.id = o.event_id
			WHERE o.status = 'CONFIRMED'`+topOrgDateSQL+`
			GROUP BY ev.organizer_id
		) tix_agg ON tix_agg.organizer_id = op.id
		LEFT JOIN (
			SELECT
				ev.organizer_id,
				SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents,
				SUM(ROUND(cr.commission_amount * 100)::BIGINT) AS commission_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			JOIN events ev ON ev.id = o.event_id
			WHERE o.status = 'CONFIRMED'`+topOrgDateSQL+`
			GROUP BY ev.organizer_id
		) rev_agg ON rev_agg.organizer_id = op.id
		ORDER BY gross_cents DESC, tickets_sold DESC, op.organization_name ASC
		LIMIT 10
	`, append(topOrgArgs, topOrgArgs...)...).Scan(&topOrgRows).Error; err != nil {
		return nil, err
	}
	for _, r := range topOrgRows {
		snap.TopOrganizers = append(snap.TopOrganizers, AdminTopOrganizerRecord{
			OrganizerID:      r.OrganizerID,
			OrganizationName: r.OrganizationName,
			ApprovedEvents:   r.ApprovedEvents,
			TicketsSold:      r.TicketsSold,
			GrossCents:       r.GrossCents,
			CommissionCents:  r.CommissionCents,
		})
	}

	// 8. Top events within [from, to]
	topEvArgs := []any{}
	topEvDateSQL := appendDateBounds("o.created_at", filter, &topEvArgs)
	var topEvRows []struct {
		EventID           uuid.UUID          `gorm:"column:event_id"`
		EventName         string             `gorm:"column:event_name"`
		Location          string             `gorm:"column:location"`
		OrganizationName  string             `gorm:"column:organization_name"`
		Status            models.EventStatus `gorm:"column:status"`
		SoldQuantity      int64              `gorm:"column:sold_quantity"`
		Capacity          int                `gorm:"column:capacity"`
		CheckedInQuantity int64              `gorm:"column:checked_in_quantity"`
		GrossCents        int64              `gorm:"column:gross_cents"`
	}
	if err := conn.Raw(`
		SELECT
			ev.id AS event_id,
			ev.name AS event_name,
			ev.location,
			op.organization_name,
			ev.status,
			COALESCE(cat_agg.sold_quantity, 0) AS sold_quantity,
			ev.capacity,
			COALESCE(chk_agg.checked_in_quantity, 0) AS checked_in_quantity,
			COALESCE(rev_agg.gross_cents, 0) AS gross_cents
		FROM events ev
		JOIN organizer_profiles op ON op.id = ev.organizer_id
		LEFT JOIN (
			SELECT event_id, SUM(sold_quantity) AS sold_quantity
			FROM ticket_categories
			GROUP BY event_id
		) cat_agg ON cat_agg.event_id = ev.id
		LEFT JOIN (
			SELECT o.event_id, COUNT(*) AS checked_in_quantity
			FROM tickets t
			JOIN order_items oi ON oi.id = t.order_item_id
			JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'CONFIRMED' AND t.status = 'USED'
			GROUP BY o.event_id
		) chk_agg ON chk_agg.event_id = ev.id
		LEFT JOIN (
			SELECT
				o.event_id,
				SUM(ROUND(cr.gross_amount * 100)::BIGINT) AS gross_cents
			FROM commission_records cr
			JOIN orders o ON o.id = cr.order_id
			WHERE o.status = 'CONFIRMED'`+topEvDateSQL+`
			GROUP BY o.event_id
		) rev_agg ON rev_agg.event_id = ev.id
		ORDER BY gross_cents DESC, sold_quantity DESC, ev.start_date DESC
		LIMIT 10
	`, topEvArgs...).Scan(&topEvRows).Error; err != nil {
		return nil, err
	}
	for _, r := range topEvRows {
		snap.TopEvents = append(snap.TopEvents, AdminTopEventRecord{
			EventID:           r.EventID,
			EventName:         r.EventName,
			Location:          r.Location,
			OrganizationName:  r.OrganizationName,
			Status:            r.Status,
			SoldQuantity:      r.SoldQuantity,
			Capacity:          r.Capacity,
			CheckedInQuantity: r.CheckedInQuantity,
			GrossCents:        r.GrossCents,
		})
	}

	return snap, nil
}

package repositories

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/models"
)

func TestPhase8Repositories_PostgreSQL(t *testing.T) {
	db := setupRepoTestDB(t)
	ctx := context.Background()

	cleanupSQL := []string{
		"DELETE FROM tickets",
		"DELETE FROM commission_records",
		"DELETE FROM commission_rules",
		"DELETE FROM payments",
		"DELETE FROM order_items",
		"DELETE FROM orders",
		"DELETE FROM reservation_items",
		"DELETE FROM reservations",
		"DELETE FROM ticket_categories",
		"DELETE FROM event_images",
		"DELETE FROM event_documents",
		"DELETE FROM events",
		"DELETE FROM organizer_documents",
		"DELETE FROM organizer_profiles",
		"DELETE FROM notifications",
	}
	for _, stmt := range cleanupSQL {
		require.NoError(t, db.Exec(stmt).Error)
	}

	userA := uuid.New()
	userB := uuid.New()
	custID := uuid.New()
	orgA := uuid.New()
	orgB := uuid.New()
	evA := uuid.New()
	catA := uuid.New()
	resA := uuid.New()
	ordA := uuid.New()
	itemA := uuid.New()
	payA := uuid.New()

	for _, u := range []struct {
		id    uuid.UUID
		email string
		role  models.UserRole
	}{
		{userA, "p8-orga-" + userA.String()[:8] + "@crowdline.et", models.RoleOrganizer},
		{userB, "p8-orgb-" + userB.String()[:8] + "@crowdline.et", models.RoleOrganizer},
		{custID, "p8-cust-" + custID.String()[:8] + "@crowdline.et", models.RoleCustomer},
	} {
		require.NoError(t, db.Exec(
			`INSERT INTO users (id, full_name, email, password_hash, role, is_active, token_version)
			 VALUES (?, 'Test User', ?, 'hash', ?, TRUE, 1)`,
			u.id, u.email, u.role,
		).Error)
	}

	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Abebe Events PLC', 'a@crowdline.et', '+251911000011', 'APPROVED'),
		        (?, ?, 'Zema Events PLC', 'b@crowdline.et', '+251911000022', 'PENDING')`,
		orgA, userA, orgB, userB,
	).Error)

	require.NoError(t, db.Exec(
		`INSERT INTO events (id, organizer_id, name, category, description, start_date, location, capacity, status)
		 VALUES (?, ?, 'Addis Jazz Night', 'CONCERT', 'Live jazz', NOW() + interval '5 days', 'Millennium Hall', 100, 'APPROVED')`,
		evA, orgA,
	).Error)

	require.NoError(t, db.Exec(
		`INSERT INTO ticket_categories (id, event_id, name, description, price, currency, total_quantity, sold_quantity, reserved_quantity, is_active)
		 VALUES (?, ?, 'VIP', 'VIP access', 1500.00, 'ETB', 50, 2, 0, TRUE)`,
		catA, evA,
	).Error)

	require.NoError(t, db.Exec(
		`INSERT INTO organizer_documents (id, organizer_id, document_type, file_name, storage_key, mime_type, file_size)
		 VALUES (?, ?, 'LICENSE', 'lic.pdf', 'org/key-1.pdf', 'application/pdf', 1024)`,
		uuid.New(), orgA,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO event_documents (id, event_id, document_type, file_name, storage_key, mime_type, file_size)
		 VALUES (?, ?, 'PERMIT', 'perm.pdf', 'evt/doc-1.pdf', 'application/pdf', 2048)`,
		uuid.New(), evA,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO event_images (id, event_id, file_name, storage_key, mime_type, file_size, is_primary)
		 VALUES (?, ?, 'cover.png', 'evt/img-1.png', 'image/png', 4096, TRUE)`,
		uuid.New(), evA,
	).Error)

	// StorageKeyLookupRepository across all 3 tables
	keyLookup := NewStorageKeyLookupRepository(db)
	foundKeys, err := keyLookup.FilterExistingKeys(ctx, []string{"org/key-1.pdf", "evt/doc-1.pdf", "evt/img-1.png", "orphan/missing.pdf"})
	require.NoError(t, err)
	require.Len(t, foundKeys, 3)
	require.NotContains(t, foundKeys, "orphan/missing.pdf")

	// CommissionRepository CRUD + ev.name join
	commRepo := NewCommissionRepository(db)
	globalRule, err := commRepo.EnsureDefaultGlobalRule(ctx, "5.00")
	require.NoError(t, err)
	evRule, err := commRepo.CreateRule(ctx, &models.CommissionRule{
		ScopeType: models.CommissionScopeEvent,
		EventID:   &evA,
		Rate:      "10.00",
		IsActive:  true,
		CreatedBy: &userA,
	})
	require.NoError(t, err)

	rules, ruleTotal, err := commRepo.ListRules(ctx, CommissionRuleListFilter{Page: 1, Limit: 20})
	require.NoError(t, err)
	require.Equal(t, int64(2), ruleTotal)
	require.Equal(t, "Addis Jazz Night", rules[0].TargetName)
	fetchedRule, err := commRepo.GetRuleByID(ctx, evRule.ID)
	require.NoError(t, err)
	require.Equal(t, "Addis Jazz Night", fetchedRule.TargetName)
	cntGlobal, err := commRepo.CountActiveGlobalRules(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), cntGlobal)
	_ = globalRule

	// Seed confirmed order, payment, tickets, commission record, and audit entry
	require.NoError(t, db.Exec(
		`INSERT INTO reservations (id, customer_id, event_id, status, expires_at) VALUES (?, ?, ?, 'CONFIRMED', NOW() + interval '10 minutes')`,
		resA, custID, evA,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO orders (id, order_number, customer_id, event_id, reservation_id, total_amount, currency, status)
		 VALUES (?, 'ORD-2026-00001', ?, ?, ?, 3000.00, 'ETB', 'CONFIRMED')`,
		ordA, custID, evA, resA,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO order_items (id, order_id, ticket_category_id, quantity, unit_price, line_total)
		 VALUES (?, ?, ?, 2, 1500.00, 3000.00)`,
		itemA, ordA, catA,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO payments (id, order_id, provider, payment_reference, idempotency_key, amount, currency, status, verified_at)
		 VALUES (?, ?, 'SKYPAY', 'PAY-2026-0001', 'idem-p8-1', 3000.00, 'ETB', 'SUCCESS', NOW())`,
		payA, ordA,
	).Error)
	require.NoError(t, commRepo.CreateRecord(ctx, &models.CommissionRecord{
		OrderID:            ordA,
		CommissionRuleID:   evRule.ID,
		GrossAmount:        "3000.00",
		Currency:           "ETB",
		CommissionRate:     "10.00",
		CommissionAmount:   "300.00",
		OrganizerNetAmount: "2700.00",
	}))
	require.NoError(t, db.Exec(
		`INSERT INTO tickets (id, ticket_number, order_item_id, ticket_sequence, qr_payload, qr_token_hash, status, checked_in_at)
		 VALUES (?, 'TKT-P8-0001', ?, 1, 'v1.TKT-P8-0001.sig1', 'hash1', 'USED', NOW()),
		        (?, 'TKT-P8-0002', ?, 2, 'v1.TKT-P8-0002.sig2', 'hash2', 'VALID', NULL)`,
		uuid.New(), itemA, uuid.New(), itemA,
	).Error)

	ip := "127.0.0.1"
	details, _ := json.Marshal(map[string]any{"order_number": "ORD-2026-00001"})
	require.NoError(t, NewAuditLogRepository(db).Create(ctx, &models.AuditLog{
		UserID:     &userA,
		Action:     "PHASE8_REPO_TEST",
		EntityType: "order",
		EntityID:   &ordA,
		Details:    details,
		IPAddress:  &ip,
	}))

	// AnalyticsRepository
	analyticsRepo := NewAnalyticsRepository(db)
	orgSnapA, err := analyticsRepo.GetOrganizerDashboardData(ctx, orgA, AnalyticsDateFilter{})
	require.NoError(t, err)
	require.Equal(t, int64(300000), orgSnapA.GrossSalesCents)
	require.Equal(t, int64(30000), orgSnapA.CommissionCents)
	require.Equal(t, int64(270000), orgSnapA.NetRevenueCents)
	require.Equal(t, int64(1), orgSnapA.TotalCheckedIn)

	orgSnapB, err := analyticsRepo.GetOrganizerDashboardData(ctx, orgB, AnalyticsDateFilter{})
	require.NoError(t, err)
	require.Equal(t, int64(0), orgSnapB.GrossSalesCents)

	adminSnap, err := analyticsRepo.GetAdminDashboardData(ctx, AnalyticsDateFilter{})
	require.NoError(t, err)
	require.Equal(t, int64(2), adminSnap.TotalOrganizers)
	require.Equal(t, int64(300000), adminSnap.GrossTransactionVolumeCents)

	// ReportRepository across all 8 SRS report slugs
	reportRepo := NewReportRepository(db)
	for _, slug := range []string{
		"organizers", "events", "ticket-sales", "transactions",
		"revenue", "commissions", "ticket-availability", "event-performance",
	} {
		ds, runErr := reportRepo.RunReport(ctx, ReportQueryFilter{
			ReportType: slug,
			Page:       1,
			Limit:      20,
		})
		require.NoError(t, runErr, "report %s failed", slug)
		require.NotEmpty(t, ds.Columns, "report %s columns empty", slug)
		require.GreaterOrEqual(t, ds.Total, int64(1), "report %s expected >= 1 row", slug)
		assertReportFinancialIntegrity(t, slug, ds)
	}

	// PaymentRepository.ListAdminPayments
	payItems, payTotal, err := NewPaymentRepository(db).ListAdminPayments(ctx, AdminPaymentListFilter{
		Query: "PAY-2026",
		Page:  1,
		Limit: 20,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), payTotal)
	require.Equal(t, "ORD-2026-00001", payItems[0].OrderNumber)

	// AuditLogQueryRepository.List
	auditItems, auditTotal, err := NewAuditLogQueryRepository(db).List(ctx, AuditLogListFilter{
		Action: "PHASE8_REPO_TEST",
		From:   func() *time.Time { ts := time.Now().UTC().Add(-1 * time.Hour); return &ts }(),
		Page:   1,
		Limit:  20,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), auditTotal)
	require.Equal(t, "127.0.0.1", *auditItems[0].Entry.IPAddress)
}

func parseReportCents(t *testing.T, raw any) int64 {
	t.Helper()
	s, ok := raw.(string)
	require.True(t, ok, "expected decimal string, got %T (%v)", raw, raw)
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimPrefix(s, "-")
	}
	parts := strings.Split(s, ".")
	require.Len(t, parts, 2, "expected canonical 2-decimal string, got %q", raw)
	require.Len(t, parts[1], 2, "expected 2 fraction digits, got %q", raw)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	require.NoError(t, err)
	frac, err := strconv.ParseInt(parts[1], 10, 64)
	require.NoError(t, err)
	total := whole*100 + frac
	if neg {
		return -total
	}
	return total
}

func assertReportFinancialIntegrity(t *testing.T, slug string, ds *ReportDataset) {
	t.Helper()
	switch slug {
	case "transactions":
		gross := parseReportCents(t, ds.Summary["gross_sales_amount"])
		comm := parseReportCents(t, ds.Summary["platform_commission_amount"])
		net := parseReportCents(t, ds.Summary["net_organizer_revenue"])
		require.Equal(t, gross, comm+net, "summary transactions gross != commission + net")
		require.Equal(t, int64(300000), gross)
		for _, row := range ds.Rows {
			rGross := parseReportCents(t, row["gross_amount"])
			rComm := parseReportCents(t, row["commission_amount"])
			rNet := parseReportCents(t, row["organizer_net_amount"])
			require.Equal(t, rGross, rComm+rNet, "row transactions gross != commission + net")
		}
	case "revenue":
		gross := parseReportCents(t, ds.Summary["gross_sales_amount"])
		comm := parseReportCents(t, ds.Summary["platform_commission_amount"])
		net := parseReportCents(t, ds.Summary["net_organizer_revenue"])
		require.Equal(t, gross, comm+net, "summary revenue gross != commission + net")
		require.Equal(t, int64(300000), gross)
		for _, row := range ds.Rows {
			rGross := parseReportCents(t, row["gross_sales"])
			rComm := parseReportCents(t, row["platform_commission"])
			rNet := parseReportCents(t, row["organizer_net_revenue"])
			require.Equal(t, rGross, rComm+rNet, "row revenue gross != commission + net")
		}
	case "commissions":
		gross := parseReportCents(t, ds.Summary["gross_amount"])
		comm := parseReportCents(t, ds.Summary["commission_amount"])
		net := parseReportCents(t, ds.Summary["organizer_net_amount"])
		require.Equal(t, gross, comm+net, "summary commissions gross != commission + net")
		require.Equal(t, int64(300000), gross)
		for _, row := range ds.Rows {
			rGross := parseReportCents(t, row["gross_amount"])
			rComm := parseReportCents(t, row["commission_amount"])
			rNet := parseReportCents(t, row["organizer_net_amount"])
			require.Equal(t, rGross, rComm+rNet, "row commissions gross != commission + net")
		}
	case "organizers":
		gross := parseReportCents(t, ds.Summary["gross_sales_amount"])
		comm := parseReportCents(t, ds.Summary["platform_commission_amount"])
		require.Equal(t, int64(300000), gross)
		require.Equal(t, int64(30000), comm)
		require.Equal(t, int64(270000), gross-comm)
	case "events", "ticket-sales":
		gross := parseReportCents(t, ds.Summary["gross_revenue_amount"])
		require.Equal(t, int64(300000), gross)
	case "event-performance":
		gross := parseReportCents(t, ds.Summary["gross_revenue_amount"])
		net := parseReportCents(t, ds.Summary["net_organizer_revenue"])
		require.Equal(t, int64(300000), gross)
		require.Equal(t, int64(270000), net)
		require.Equal(t, int64(30000), gross-net)
	case "ticket-availability":
		require.Equal(t, int64(2), ds.Summary["total_sold"])
	default:
		t.Fatalf("unexpected report slug %q", slug)
	}
}

func TestCommissionLockRuleTargetConcurrency_PostgreSQL(t *testing.T) {
	db := setupRepoTestDB(t)
	ctx := context.Background()
	txMgr := database.NewTransactionManager(db)
	commRepo := NewCommissionRepository(db)

	userID := uuid.New()
	orgID := uuid.New()
	adminID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, full_name, email, password_hash, role, is_active)
		 VALUES (?, 'Lock Org', ?, 'hash', 'ORGANIZER', TRUE),
		        (?, 'Lock Admin', ?, 'hash', 'ADMIN', TRUE)`,
		userID, "lock-org-"+userID.String()[:8]+"@crowdline.et",
		adminID, "lock-admin-"+adminID.String()[:8]+"@crowdline.et",
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Lock Org PLC', 'lock@crowdline.et', '+251911000010', 'APPROVED')`,
		orgID, userID,
	).Error)

	_, err := commRepo.EnsureDefaultGlobalRule(ctx, "5.00")
	require.NoError(t, err)
	globalCount, err := commRepo.CountActiveGlobalRules(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, globalCount, int64(1))

	const workers = 6
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		rate := strconv.Itoa(6+i) + ".00"
		wg.Add(1)
		go func(rateStr string) {
			defer wg.Done()
			txErr := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
				if lErr := commRepo.LockRuleTarget(txCtx, models.CommissionScopeOrganizer, &orgID, nil); lErr != nil {
					return lErr
				}
				prev, lErr := commRepo.LockActiveRuleForTarget(txCtx, models.CommissionScopeOrganizer, &orgID, nil)
				if lErr != nil {
					return lErr
				}
				if prev != nil {
					if dErr := commRepo.DeactivateRule(txCtx, prev.ID); dErr != nil {
						return dErr
					}
				}
				_, cErr := commRepo.CreateRule(txCtx, &models.CommissionRule{
					ScopeType:   models.CommissionScopeOrganizer,
					OrganizerID: &orgID,
					Rate:        rateStr,
					IsActive:    true,
					CreatedBy:   &adminID,
				})
				return cErr
			})
			errCh <- txErr
		}(rate)
	}
	wg.Wait()
	close(errCh)

	for txErr := range errCh {
		require.NoError(t, txErr)
	}

	var activeOrgRules int64
	require.NoError(t, db.Raw(
		`SELECT COUNT(*) FROM commission_rules WHERE scope_type = 'ORGANIZER' AND organizer_id = ? AND is_active = TRUE`,
		orgID,
	).Scan(&activeOrgRules).Error)
	require.Equal(t, int64(1), activeOrgRules)
}

package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
)

var expectedTables = []string{
	"audit_logs",
	"commission_records",
	"commission_rules",
	"event_documents",
	"event_images",
	"events",
	"notifications",
	"order_items",
	"orders",
	"organizer_documents",
	"organizer_profiles",
	"payments",
	"refresh_tokens",
	"reservation_items",
	"reservations",
	"ticket_categories",
	"tickets",
	"users",
}

var expectedNamedIndexes = []string{
	// 5 named UNIQUE constraints from 000001_initial_schema
	"uq_order_items_order_category",
	"uq_payments_order_idempotency",
	"uq_reservation_items_reservation_category",
	"uq_ticket_categories_event_name",
	"uq_tickets_order_item_sequence",
	// 8 partial/expression unique indexes from 000002_indexes
	"uq_active_event_commission",
	"uq_active_global_commission",
	"uq_active_organizer_commission",
	"uq_event_images_primary",
	"uq_payments_one_pending_per_order",
	"uq_payments_one_success_per_order",
	"uq_payments_provider_ref",
	"uq_users_email_lower",
	// 30 query & FK indexes from 000002_indexes
	"idx_audit_logs_entity_created_at",
	"idx_audit_logs_user_id_created_at",
	"idx_commission_records_commission_rule_id",
	"idx_commission_records_created_at",
	"idx_commission_rules_event_id",
	"idx_commission_rules_organizer_id",
	"idx_event_documents_event_id",
	"idx_event_images_event_id",
	"idx_events_category_start_date",
	"idx_events_organizer_id_status",
	"idx_events_status_start_date",
	"idx_notifications_user_id_read_created_at",
	"idx_order_items_ticket_category_id",
	"idx_orders_customer_id_created_at",
	"idx_orders_event_id_status",
	"idx_orders_status_created_at",
	"idx_organizer_documents_organizer_id",
	"idx_organizer_profiles_approval_status",
	"idx_payments_order_id_created_at",
	"idx_payments_status_created_at",
	"idx_refresh_tokens_expires_at",
	"idx_refresh_tokens_family_id",
	"idx_refresh_tokens_user_id",
	"idx_reservation_items_ticket_category_id",
	"idx_reservations_active_expires_at",
	"idx_reservations_customer_id_status",
	"idx_reservations_event_id_status",
	"idx_ticket_categories_event_id_active",
	"idx_tickets_order_item_id_status",
	"idx_users_role_active",
}

var expectedFunctions = []string{
	"enforce_event_capacity",
	"prevent_audit_log_mutation",
	"set_updated_at",
}

var expectedTriggers = []string{
	"audit_logs.trg_audit_logs_prevent_truncate",
	"audit_logs.trg_audit_logs_prevent_update_delete",
	"commission_rules.trg_commission_rules_set_updated_at",
	"events.trg_events_enforce_event_capacity",
	"events.trg_events_set_updated_at",
	"orders.trg_orders_set_updated_at",
	"organizer_profiles.trg_organizer_profiles_set_updated_at",
	"payments.trg_payments_set_updated_at",
	"reservations.trg_reservations_set_updated_at",
	"ticket_categories.trg_ticket_categories_enforce_event_capacity",
	"ticket_categories.trg_ticket_categories_set_updated_at",
	"users.trg_users_set_updated_at",
}

func TestMigrationsLifecycle(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	if os.Getenv("TEST_MIGRATION_LIFECYCLE") != "1" {
		t.Skip("TEST_MIGRATION_LIFECYCLE=1 is not set; skipping destructive migration lifecycle test")
	}

	db := openTestSQLDB(t, dsn)
	m := newTestMigrator(t, dsn)

	// 1. Up through 000004
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up failed: %v", err)
	}
	assertSchemaVersion(t, m, 4, false)
	assertSchemaInventoryAndDefinitions(t, db, false)

	// 2. Down -all and verify application schema is completely empty
	if err := m.Down(); err != nil {
		t.Fatalf("migrate down -all failed: %v", err)
	}
	assertEmptyApplicationSchema(t, db)

	// 3. Re-apply Up and verify final schema inventory and definitions
	if err := m.Up(); err != nil {
		t.Fatalf("migrate re-up failed: %v", err)
	}
	assertSchemaVersion(t, m, 4, false)
	assertSchemaInventoryAndDefinitions(t, db, false)
}

func assertSchemaVersion(t *testing.T, m *migrate.Migrate, expectedVersion uint, expectedDirty bool) {
	t.Helper()

	version, dirty, err := m.Version()
	if err != nil {
		t.Fatalf("read migration version: %v", err)
	}
	if version != expectedVersion || dirty != expectedDirty {
		t.Fatalf("expected migration version=%d dirty=%v, got version=%d dirty=%v", expectedVersion, expectedDirty, version, dirty)
	}
}

func assertEmptyApplicationSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()

	var remainingTables, remainingIndexes, remainingFuncs, remainingTriggers int
	err := db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM information_schema.tables
			 WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> 'schema_migrations'),
			(SELECT count(*) FROM pg_indexes
			 WHERE schemaname = 'public' AND (indexname LIKE 'uq_%' OR indexname LIKE 'idx_%')),
			(SELECT count(*) FROM pg_proc p
			 JOIN pg_namespace n ON p.pronamespace = n.oid
			 WHERE n.nspname = 'public'),
			(SELECT count(*) FROM pg_trigger t
			 JOIN pg_class c ON t.tgrelid = c.oid
			 JOIN pg_namespace n ON c.relnamespace = n.oid
			 WHERE n.nspname = 'public' AND NOT t.tgisinternal)
	`).Scan(&remainingTables, &remainingIndexes, &remainingFuncs, &remainingTriggers)
	if err != nil {
		t.Fatalf("query empty schema state: %v", err)
	}

	if remainingTables != 0 || remainingIndexes != 0 || remainingFuncs != 0 || remainingTriggers != 0 {
		t.Fatalf(
			"expected empty application schema after down -all, got tables=%d indexes=%d funcs=%d triggers=%d",
			remainingTables, remainingIndexes, remainingFuncs, remainingTriggers,
		)
	}
}

func assertSchemaInventoryAndDefinitions(t *testing.T, db *sql.DB, allowTransactionTestTable bool) {
	t.Helper()
	ctx := context.Background()

	tableFilter := `table_name <> 'schema_migrations'`
	if allowTransactionTestTable {
		tableFilter = `table_name NOT IN ('schema_migrations', 'transaction_test_records')`
	}

	tables := queryStringSlice(t, db, ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_type = 'BASE TABLE'
		  AND `+tableFilter+`
		ORDER BY table_name
	`)
	wantTables := append([]string(nil), expectedTables...)
	sort.Strings(wantTables)
	if !reflect.DeepEqual(tables, wantTables) {
		t.Fatalf("table mismatch:\n got: %v\nwant: %v", tables, wantTables)
	}

	indexes := queryStringSlice(t, db, ctx, `
		SELECT indexname
		FROM pg_indexes
		WHERE schemaname = 'public'
		  AND (indexname LIKE 'uq_%' OR indexname LIKE 'idx_%')
		ORDER BY indexname
	`)
	wantIndexes := append([]string(nil), expectedNamedIndexes...)
	sort.Strings(wantIndexes)
	if !reflect.DeepEqual(indexes, wantIndexes) {
		t.Fatalf("named index mismatch:\n got: %v\nwant: %v", indexes, wantIndexes)
	}

	// Verify key partial/expression unique index definitions
	indexDefs := map[string][]string{
		"uq_users_email_lower":              {"UNIQUE INDEX", "lower((email)::text)"},
		"uq_event_images_primary":           {"UNIQUE INDEX", "WHERE (is_primary = true)"},
		"uq_payments_provider_ref":          {"UNIQUE INDEX", "WHERE (provider_reference IS NOT NULL)"},
		"uq_payments_one_pending_per_order": {"UNIQUE INDEX", "INITIATING", "PENDING", "INITIATION_UNKNOWN"},
		"uq_payments_one_success_per_order": {"UNIQUE INDEX", "SUCCESS"},
		"uq_active_global_commission":       {"UNIQUE INDEX", "GLOBAL", "is_active = true"},
		"uq_active_organizer_commission":    {"UNIQUE INDEX", "ORGANIZER", "is_active = true"},
		"uq_active_event_commission":        {"UNIQUE INDEX", "EVENT", "is_active = true"},
	}
	for idxName, fragments := range indexDefs {
		var def string
		if err := db.QueryRowContext(ctx, `
			SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1
		`, idxName).Scan(&def); err != nil {
			t.Fatalf("read indexdef for %s: %v", idxName, err)
		}
		for _, frag := range fragments {
			if !strings.Contains(def, frag) {
				t.Fatalf("index %s definition %q missing fragment %q", idxName, def, frag)
			}
		}
	}

	funcs := queryStringSlice(t, db, ctx, `
		SELECT p.proname
		FROM pg_proc p
		JOIN pg_namespace n ON p.pronamespace = n.oid
		WHERE n.nspname = 'public'
		ORDER BY p.proname
	`)
	wantFuncs := append([]string(nil), expectedFunctions...)
	sort.Strings(wantFuncs)
	if !reflect.DeepEqual(funcs, wantFuncs) {
		t.Fatalf("function mismatch:\n got: %v\nwant: %v", funcs, wantFuncs)
	}

	var capFnDef string
	if err := db.QueryRowContext(ctx, `SELECT pg_get_functiondef('enforce_event_capacity()'::regprocedure)`).Scan(&capFnDef); err != nil {
		t.Fatalf("read enforce_event_capacity definition: %v", err)
	}
	for _, frag := range []string{"TG_TABLE_NAME = 'events'", "v_allocated bigint", "FOR UPDATE", "check_violation"} {
		if !strings.Contains(strings.ToLower(capFnDef), strings.ToLower(frag)) {
			t.Fatalf("enforce_event_capacity definition missing %q:\n%s", frag, capFnDef)
		}
	}

	triggers := queryStringSlice(t, db, ctx, `
		SELECT c.relname || '.' || t.tgname
		FROM pg_trigger t
		JOIN pg_class c ON t.tgrelid = c.oid
		JOIN pg_namespace n ON c.relnamespace = n.oid
		WHERE n.nspname = 'public' AND NOT t.tgisinternal
		ORDER BY 1
	`)
	wantTriggers := append([]string(nil), expectedTriggers...)
	sort.Strings(wantTriggers)
	if !reflect.DeepEqual(triggers, wantTriggers) {
		t.Fatalf("trigger mismatch:\n got: %v\nwant: %v", triggers, wantTriggers)
	}
}

func queryStringSlice(t *testing.T, db *sql.DB, ctx context.Context, query string) []string {
	t.Helper()

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		t.Fatalf("query slice: %v", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var val string
		if err := rows.Scan(&val); err != nil {
			t.Fatalf("scan string: %v", err)
		}
		out = append(out, val)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate rows: %v", err)
	}
	return out
}

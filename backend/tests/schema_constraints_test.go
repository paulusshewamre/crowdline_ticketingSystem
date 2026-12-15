package tests

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func seedOrganizerFixture(t *testing.T, ctx context.Context, conn *pgx.Conn, suffix string) (userID string, orgID string) {
	t.Helper()

	email := fmt.Sprintf("org-%s@crowdline.et", suffix)
	if err := conn.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Organizer User', $1, 'hash', 'ORGANIZER')
		RETURNING id
	`, email).Scan(&userID); err != nil {
		t.Fatalf("insert organizer user: %v", err)
	}

	if err := conn.QueryRow(ctx, `
		INSERT INTO organizer_profiles (user_id, organization_name, contact_email, contact_phone, approval_status)
		VALUES ($1, $2, $3, '+251911000000', 'APPROVED')
		RETURNING id
	`, userID, "Org "+suffix, email).Scan(&orgID); err != nil {
		t.Fatalf("insert organizer profile: %v", err)
	}

	return userID, orgID
}

func seedEventFixture(t *testing.T, ctx context.Context, conn *pgx.Conn, orgID string, name string, capacity int) string {
	t.Helper()

	var eventID string
	if err := conn.QueryRow(ctx, `
		INSERT INTO events (organizer_id, name, category, description, start_date, location, capacity, status)
		VALUES ($1, $2, 'CONCERT', 'Test event', NOW() + interval '10 days', 'Addis Ababa', $3, 'APPROVED')
		RETURNING id
	`, orgID, name, capacity).Scan(&eventID); err != nil {
		t.Fatalf("insert event: %v", err)
	}

	return eventID
}

func TestSchemaInventoryAndDefinitions(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	db := openTestSQLDB(t, dsn)
	assertSchemaInventoryAndDefinitions(t, db, true)
}

func TestCoreCheckAndForeignKeyConstraints(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. users: uppercase email, invalid role, non-positive token_version rejected
	if _, err := tx.Exec(ctx, `SAVEPOINT sp_users`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO users (full_name, email, password_hash, role) VALUES ('U', 'Upper@Crowdline.ET', 'h', 'CUSTOMER')`)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_users`)

	_, err = tx.Exec(ctx, `INSERT INTO users (full_name, email, password_hash, role) VALUES ('U', 'role@crowdline.et', 'h', 'SUPERADMIN')`)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_users`)

	_, err = tx.Exec(ctx, `INSERT INTO users (full_name, email, password_hash, role, token_version) VALUES ('U', 'tv@crowdline.et', 'h', 'CUSTOMER', 0)`)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_users`)

	// Seed valid customer, organizer, event
	var custID, orgUserID, orgID, eventID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Customer', 'chk-cust@crowdline.et', 'h', 'CUSTOMER') RETURNING id
	`).Scan(&custID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Org', 'chk-org@crowdline.et', 'h', 'ORGANIZER') RETURNING id
	`).Scan(&orgUserID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO organizer_profiles (user_id, organization_name, contact_email, contact_phone, approval_status)
		VALUES ($1, 'Check Org', 'chk-org@crowdline.et', '+251911000001', 'APPROVED') RETURNING id
	`, orgUserID).Scan(&orgID); err != nil {
		t.Fatal(err)
	}

	// 2. events: end_date NULL allowed, end_date < start_date rejected, capacity <= 0 rejected
	if err := tx.QueryRow(ctx, `
		INSERT INTO events (organizer_id, name, category, description, start_date, end_date, location, capacity, status)
		VALUES ($1, 'NullEnd', 'CONCERT', 'desc', NOW() + interval '5 days', NULL, 'Addis', 100, 'APPROVED')
		RETURNING id
	`, orgID).Scan(&eventID); err != nil {
		t.Fatalf("expected NULL end_date event to succeed: %v", err)
	}

	_, _ = tx.Exec(ctx, `SAVEPOINT sp_events`)
	_, err = tx.Exec(ctx, `
		INSERT INTO events (organizer_id, name, category, description, start_date, end_date, location, capacity, status)
		VALUES ($1, 'BadEnd', 'CONCERT', 'desc', NOW() + interval '5 days', NOW() + interval '4 days', 'Addis', 100, 'DRAFT')
	`, orgID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_events`)

	_, err = tx.Exec(ctx, `
		INSERT INTO events (organizer_id, name, category, description, start_date, location, capacity, status)
		VALUES ($1, 'ZeroCap', 'CONCERT', 'desc', NOW() + interval '5 days', 'Addis', 0, 'DRAFT')
	`, orgID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_events`)

	// 3. ticket_categories: active=TRUE & total=0 rejected; active=FALSE & total=0 allowed;
	//    sold+reserved > total rejected; invalid currency rejected
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_cats`)
	_, err = tx.Exec(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'ZeroActive', 'desc', 100.00, 'ETB', 0, TRUE)
	`, eventID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_cats`)

	if _, err := tx.Exec(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'ZeroInactive', 'desc', 100.00, 'ETB', 0, FALSE)
	`, eventID); err != nil {
		t.Fatalf("expected inactive category with total_quantity=0 to succeed: %v", err)
	}

	var catID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, sold_quantity, reserved_quantity, is_active)
		VALUES ($1, 'VIP', 'VIP benefits', 250.00, 'ETB', 10, 6, 4, TRUE)
		RETURNING id
	`, eventID).Scan(&catID); err != nil {
		t.Fatalf("insert valid ticket category: %v", err)
	}

	_, _ = tx.Exec(ctx, `SAVEPOINT sp_cats_cap`)
	_, err = tx.Exec(ctx, `UPDATE ticket_categories SET reserved_quantity = 5 WHERE id = $1`, catID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_cats_cap`)

	_, err = tx.Exec(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'BadCur', 'desc', 100.00, 'etb', 5, TRUE)
	`, eventID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_cats_cap`)

	// 4. order_items line_total = quantity * unit_price and ON DELETE RESTRICT financial protection
	var resID, orderID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO reservations (customer_id, event_id, expires_at)
		VALUES ($1, $2, NOW() + interval '10 minutes') RETURNING id
	`, custID, eventID).Scan(&resID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO orders (order_number, customer_id, event_id, reservation_id, total_amount, currency)
		VALUES ('ORD-CHK-1', $1, $2, $3, 500.00, 'ETB') RETURNING id
	`, custID, eventID, resID).Scan(&orderID); err != nil {
		t.Fatal(err)
	}

	_, _ = tx.Exec(ctx, `SAVEPOINT sp_order_items`)
	_, err = tx.Exec(ctx, `
		INSERT INTO order_items (order_id, ticket_category_id, quantity, unit_price, line_total)
		VALUES ($1, $2, 2, 250.00, 499.00)
	`, orderID, catID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_order_items`)

	if _, err := tx.Exec(ctx, `
		INSERT INTO order_items (order_id, ticket_category_id, quantity, unit_price, line_total)
		VALUES ($1, $2, 2, 250.00, 500.00)
	`, orderID, catID); err != nil {
		t.Fatalf("insert valid order item: %v", err)
	}

	// ON DELETE RESTRICT: deleting order referenced by order_items must fail with 23503
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_restrict`)
	_, err = tx.Exec(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
	assertPgErrorCode(t, err, "23503")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_restrict`)

	// 5. commission_rules scope check & commission_records arithmetic check
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_comm`)
	_, err = tx.Exec(ctx, `INSERT INTO commission_rules (scope_type, organizer_id, rate) VALUES ('GLOBAL', $1, 5.00)`, orgID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm`)

	_, err = tx.Exec(ctx, `INSERT INTO commission_rules (scope_type, rate) VALUES ('ORGANIZER', 5.00)`)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm`)

	_, err = tx.Exec(ctx, `INSERT INTO commission_rules (scope_type, organizer_id, event_id, rate) VALUES ('EVENT', $1, $2, 5.00)`, orgID, eventID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm`)

	var ruleID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO commission_rules (scope_type, event_id, rate, is_active)
		VALUES ('EVENT', $1, 10.00, TRUE) RETURNING id
	`, eventID).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}

	_, _ = tx.Exec(ctx, `SAVEPOINT sp_comm_rec`)
	_, err = tx.Exec(ctx, `
		INSERT INTO commission_records (order_id, commission_rule_id, gross_amount, currency, commission_rate, commission_amount, organizer_net_amount)
		VALUES ($1, $2, 500.00, 'ETB', 10.00, 50.00, 449.00)
	`, orderID, ruleID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm_rec`)

	if _, err := tx.Exec(ctx, `
		INSERT INTO commission_records (order_id, commission_rule_id, gross_amount, currency, commission_rate, commission_amount, organizer_net_amount)
		VALUES ($1, $2, 500.00, 'ETB', 10.00, 50.00, 450.00)
	`, orderID, ruleID); err != nil {
		t.Fatalf("insert valid commission record: %v", err)
	}
}

func TestPartialAndExpressionUniqueIndexes(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. uq_users_email_lower
	var custID, orgUserID, orgID, event1ID, event2ID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Dup', 'dup@crowdline.et', 'h', 'CUSTOMER') RETURNING id
	`).Scan(&custID); err != nil {
		t.Fatal(err)
	}
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_email`)
	_, err = tx.Exec(ctx, `INSERT INTO users (full_name, email, password_hash, role) VALUES ('Dup2', 'dup@crowdline.et', 'h', 'CUSTOMER')`)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_email`)

	if err := tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Org', 'idx-org@crowdline.et', 'h', 'ORGANIZER') RETURNING id
	`).Scan(&orgUserID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO organizer_profiles (user_id, organization_name, contact_email, contact_phone, approval_status)
		VALUES ($1, 'Idx Org', 'idx-org@crowdline.et', '+251911000002', 'APPROVED') RETURNING id
	`, orgUserID).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO events (organizer_id, name, category, description, start_date, location, capacity, status)
		VALUES ($1, 'Ev1', 'CONCERT', 'd', NOW() + interval '5 days', 'Addis', 100, 'APPROVED') RETURNING id
	`, orgID).Scan(&event1ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO events (organizer_id, name, category, description, start_date, location, capacity, status)
		VALUES ($1, 'Ev2', 'CONCERT', 'd', NOW() + interval '6 days', 'Addis', 100, 'APPROVED') RETURNING id
	`, orgID).Scan(&event2ID); err != nil {
		t.Fatal(err)
	}

	// 2. uq_event_images_primary
	if _, err := tx.Exec(ctx, `
		INSERT INTO event_images (event_id, file_name, storage_key, mime_type, file_size, is_primary)
		VALUES ($1, 'a.jpg', 'k1', 'image/jpeg', 100, TRUE),
		       ($1, 'b.jpg', 'k2', 'image/jpeg', 100, FALSE),
		       ($1, 'c.jpg', 'k3', 'image/jpeg', 100, FALSE),
		       ($2, 'd.jpg', 'k4', 'image/jpeg', 100, TRUE)
	`, event1ID, event2ID); err != nil {
		t.Fatalf("insert allowed primary/secondary images: %v", err)
	}
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_img`)
	_, err = tx.Exec(ctx, `
		INSERT INTO event_images (event_id, file_name, storage_key, mime_type, file_size, is_primary)
		VALUES ($1, 'e.jpg', 'k5', 'image/jpeg', 100, TRUE)
	`, event1ID)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_img`)

	// 3. Payments partial unique indexes
	var res1ID, res2ID, ord1ID, ord2ID string
	_ = tx.QueryRow(ctx, `INSERT INTO reservations (customer_id, event_id, expires_at) VALUES ($1, $2, NOW() + interval '10 min') RETURNING id`, custID, event1ID).Scan(&res1ID)
	_ = tx.QueryRow(ctx, `INSERT INTO reservations (customer_id, event_id, expires_at) VALUES ($1, $2, NOW() + interval '10 min') RETURNING id`, custID, event2ID).Scan(&res2ID)
	_ = tx.QueryRow(ctx, `INSERT INTO orders (order_number, customer_id, event_id, reservation_id, total_amount, currency) VALUES ('ORD-IDX-1', $1, $2, $3, 100.00, 'ETB') RETURNING id`, custID, event1ID, res1ID).Scan(&ord1ID)
	_ = tx.QueryRow(ctx, `INSERT INTO orders (order_number, customer_id, event_id, reservation_id, total_amount, currency) VALUES ('ORD-IDX-2', $1, $2, $3, 100.00, 'ETB') RETURNING id`, custID, event2ID, res2ID).Scan(&ord2ID)

	// Multiple NULL provider_reference allowed across orders
	if _, err := tx.Exec(ctx, `
		INSERT INTO payments (order_id, payment_reference, provider_reference, idempotency_key, amount, currency, status)
		VALUES ($1, 'PREF-1', NULL, 'ik-1', 100.00, 'ETB', 'INITIATING'),
		       ($2, 'PREF-2', NULL, 'ik-1', 100.00, 'ETB', 'INITIATION_UNKNOWN')
	`, ord1ID, ord2ID); err != nil {
		t.Fatalf("insert NULL provider_reference payments: %v", err)
	}

	// Second in-flight payment on ord1 rejected
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_pay`)
	_, err = tx.Exec(ctx, `
		INSERT INTO payments (order_id, payment_reference, idempotency_key, amount, currency, status)
		VALUES ($1, 'PREF-1B', 'ik-2', 100.00, 'ETB', 'PENDING')
	`, ord1ID)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_pay`)

	// After FAILED, retry succeeds; SUCCESS allows only one SUCCESS per order and unique (provider, provider_reference)
	if _, err := tx.Exec(ctx, `UPDATE payments SET status = 'FAILED' WHERE payment_reference = 'PREF-1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO payments (order_id, provider, payment_reference, provider_reference, idempotency_key, amount, currency, status)
		VALUES ($1, 'SKYPAY', 'PREF-1C', 'SKY-REF-1', 'ik-3', 100.00, 'ETB', 'SUCCESS')
	`, ord1ID); err != nil {
		t.Fatalf("insert retry SUCCESS payment: %v", err)
	}

	_, _ = tx.Exec(ctx, `SAVEPOINT sp_pay2`)
	_, err = tx.Exec(ctx, `
		INSERT INTO payments (order_id, provider, payment_reference, provider_reference, idempotency_key, amount, currency, status)
		VALUES ($1, 'SKYPAY', 'PREF-1D', 'SKY-REF-2', 'ik-4', 100.00, 'ETB', 'SUCCESS')
	`, ord1ID)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_pay2`)

	_, err = tx.Exec(ctx, `
		INSERT INTO payments (order_id, provider, payment_reference, provider_reference, idempotency_key, amount, currency, status)
		VALUES ($1, 'SKYPAY', 'PREF-2B', 'SKY-REF-1', 'ik-2', 100.00, 'ETB', 'FAILED')
	`, ord2ID)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_pay2`)

	// 4. Commission partial unique indexes (multi inactive allowed, 2nd active per scope rejected)
	if _, err := tx.Exec(ctx, `
		INSERT INTO commission_rules (scope_type, rate, is_active)
		VALUES ('GLOBAL', 1.00, FALSE), ('GLOBAL', 2.00, FALSE), ('GLOBAL', 5.00, TRUE)
	`); err != nil {
		t.Fatalf("insert allowed global commission rules: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO commission_rules (scope_type, organizer_id, rate, is_active)
		VALUES ('ORGANIZER', $1, 3.00, FALSE), ('ORGANIZER', $1, 4.00, TRUE)
	`, orgID); err != nil {
		t.Fatalf("insert allowed organizer commission rules: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO commission_rules (scope_type, event_id, rate, is_active)
		VALUES ('EVENT', $1, 2.00, FALSE), ('EVENT', $1, 3.00, TRUE)
	`, event1ID); err != nil {
		t.Fatalf("insert allowed event commission rules: %v", err)
	}

	_, _ = tx.Exec(ctx, `SAVEPOINT sp_comm_uq`)
	_, err = tx.Exec(ctx, `INSERT INTO commission_rules (scope_type, rate, is_active) VALUES ('GLOBAL', 6.00, TRUE)`)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm_uq`)

	_, err = tx.Exec(ctx, `INSERT INTO commission_rules (scope_type, organizer_id, rate, is_active) VALUES ('ORGANIZER', $1, 6.00, TRUE)`, orgID)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm_uq`)

	_, err = tx.Exec(ctx, `INSERT INTO commission_rules (scope_type, event_id, rate, is_active) VALUES ('EVENT', $1, 6.00, TRUE)`, event1ID)
	assertPgErrorCode(t, err, "23505")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm_uq`)
}

func TestSetUpdatedAtTrigger(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	var userID string
	var before, after time.Time

	email := fmt.Sprintf("updated-at-%d@crowdline.et", time.Now().UnixNano())
	if err := conn.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Before', $1, 'h', 'CUSTOMER')
		RETURNING id, updated_at
	`, email).Scan(&userID, &before); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	time.Sleep(25 * time.Millisecond)

	if err := conn.QueryRow(ctx, `
		UPDATE users SET full_name = 'After' WHERE id = $1 RETURNING updated_at
	`, userID).Scan(&after); err != nil {
		t.Fatalf("update user: %v", err)
	}

	if !after.After(before) {
		t.Fatalf("expected set_updated_at to advance updated_at across transactions (before=%v, after=%v)", before, after)
	}
}

func TestAuditLogAppendOnlyAndUserDeactivation(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	var userID, auditID string
	email := fmt.Sprintf("audit-%d@crowdline.et", time.Now().UnixNano())
	if err := conn.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ('Audit User', $1, 'h', 'CUSTOMER')
		RETURNING id
	`, email).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if err := conn.QueryRow(ctx, `
		INSERT INTO audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'USER_REGISTERED', 'USER', $1)
		RETURNING id
	`, userID).Scan(&auditID); err != nil {
		t.Fatalf("insert audit log: %v", err)
	}

	// Owner UPDATE, DELETE, TRUNCATE must fail with append-only trigger exception
	for _, stmt := range []struct {
		name  string
		query string
		args  []any
	}{
		{"UPDATE", `UPDATE audit_logs SET action = 'TAMPERED' WHERE id = $1`, []any{auditID}},
		{"DELETE", `DELETE FROM audit_logs WHERE id = $1`, []any{auditID}},
		{"TRUNCATE", `TRUNCATE TABLE audit_logs`, nil},
	} {
		_, err := conn.Exec(ctx, stmt.query, stmt.args...)
		if err == nil || !strings.Contains(err.Error(), "audit_logs is append-only") {
			t.Fatalf("expected append-only trigger rejection on %s, got: %v", stmt.name, err)
		}
	}

	// Normal deactivation must succeed
	var isActive bool
	var tokenVersion int
	if err := conn.QueryRow(ctx, `
		UPDATE users
		SET is_active = FALSE, token_version = token_version + 1
		WHERE id = $1
		RETURNING is_active, token_version
	`, userID).Scan(&isActive, &tokenVersion); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	if isActive || tokenVersion != 2 {
		t.Fatalf("expected is_active=false token_version=2, got is_active=%v token_version=%d", isActive, tokenVersion)
	}

	// Hard delete of referenced user must fail because ON DELETE SET NULL triggers append-only guard
	_, err := conn.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err == nil || !strings.Contains(err.Error(), "audit_logs is append-only") {
		t.Fatalf("expected DELETE FROM users to be rejected by audit_logs append-only trigger, got: %v", err)
	}
}

func TestRuntimeRolePrivileges(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	// 1. Verify crowdline_app role attributes from 000004
	var rolSuper, rolInherit, rolCreateRole, rolCreateDB, rolCanLogin bool
	if err := conn.QueryRow(ctx, `
		SELECT rolsuper, rolinherit, rolcreaterole, rolcreatedb, rolcanlogin
		FROM pg_roles WHERE rolname = 'crowdline_app'
	`).Scan(&rolSuper, &rolInherit, &rolCreateRole, &rolCreateDB, &rolCanLogin); err != nil {
		t.Fatalf("query pg_roles for crowdline_app: %v", err)
	}
	if rolSuper || rolCreateRole || rolCreateDB || rolCanLogin {
		t.Fatalf("unexpected crowdline_app attributes: super=%v createrole=%v createdb=%v canlogin=%v", rolSuper, rolCreateRole, rolCreateDB, rolCanLogin)
	}

	// 2. Verify PUBLIC has zero table grants on application tables
	var publicGrants int
	if err := conn.QueryRow(ctx, `
		SELECT count(*)
		FROM information_schema.role_table_grants
		WHERE table_schema = 'public' AND grantee = 'PUBLIC'
	`).Scan(&publicGrants); err != nil {
		t.Fatalf("query PUBLIC grants: %v", err)
	}
	if publicGrants != 0 {
		t.Fatalf("expected 0 PUBLIC table grants, got %d", publicGrants)
	}

	// 3. Test runtime privileges under SET ROLE crowdline_app
	if _, err := conn.Exec(ctx, `SET ROLE crowdline_app`); err != nil {
		t.Fatalf("SET ROLE crowdline_app: %v", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `RESET ROLE`) }()

	var appAuditID string
	if err := conn.QueryRow(ctx, `
		INSERT INTO audit_logs (action, entity_type) VALUES ('APP_PRIV_TEST', 'SYSTEM') RETURNING id
	`).Scan(&appAuditID); err != nil {
		t.Fatalf("expected crowdline_app INSERT on audit_logs to succeed: %v", err)
	}

	var seen int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE id = $1`, appAuditID).Scan(&seen); err != nil || seen != 1 {
		t.Fatalf("expected crowdline_app SELECT on audit_logs to succeed, seen=%d err=%v", seen, err)
	}

	_, err := conn.Exec(ctx, `UPDATE audit_logs SET action = 'HACK' WHERE id = $1`, appAuditID)
	assertPgErrorCode(t, err, "42501")

	_, err = conn.Exec(ctx, `DELETE FROM audit_logs WHERE id = $1`, appAuditID)
	assertPgErrorCode(t, err, "42501")

	_, err = conn.Exec(ctx, `TRUNCATE TABLE audit_logs`)
	assertPgErrorCode(t, err, "42501")

	_, err = conn.Exec(ctx, `SELECT count(*) FROM schema_migrations`)
	assertPgErrorCode(t, err, "42501")

	// Operational DML + triggers must work as crowdline_app
	suffix := fmt.Sprintf("app-%d", time.Now().UnixNano())
	userID, orgID := seedOrganizerFixture(t, ctx, conn, suffix)
	eventID := seedEventFixture(t, ctx, conn, orgID, "App Role Event", 20)
	if _, err := conn.Exec(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'General', 'Access', 100.00, 'ETB', 10, TRUE)
	`, eventID); err != nil {
		t.Fatalf("expected crowdline_app DML + enforce_event_capacity trigger to succeed: %v", err)
	}

	_, _ = conn.Exec(ctx, `DELETE FROM ticket_categories WHERE event_id = $1`, eventID)
	_, _ = conn.Exec(ctx, `DELETE FROM events WHERE id = $1`, eventID)
	_, _ = conn.Exec(ctx, `DELETE FROM organizer_profiles WHERE id = $1`, orgID)
	_, _ = conn.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
}

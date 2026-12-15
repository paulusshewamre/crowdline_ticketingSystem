package tests

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func verifyCommittedCapacityInvariant(t *testing.T, ctx context.Context, conn *pgx.Conn, eventID string) (int, int) {
	t.Helper()

	var capacity, sum int
	if err := conn.QueryRow(ctx, `SELECT capacity FROM events WHERE id = $1`, eventID).Scan(&capacity); err != nil {
		t.Fatalf("query event capacity: %v", err)
	}
	if err := conn.QueryRow(ctx, `SELECT COALESCE(SUM(total_quantity), 0) FROM ticket_categories WHERE event_id = $1`, eventID).Scan(&sum); err != nil {
		t.Fatalf("query category sum: %v", err)
	}
	if sum > capacity {
		t.Fatalf("capacity invariant violated for event %s: sum=%d > capacity=%d", eventID, sum, capacity)
	}
	return sum, capacity
}

func TestEventCapacityTriggerSequential(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID, orgID, ev1ID, ev2ID, cat1ID string
	_ = tx.QueryRow(ctx, `INSERT INTO users (full_name, email, password_hash, role) VALUES ('SeqOrg', 'seq-org@crowdline.et', 'h', 'ORGANIZER') RETURNING id`).Scan(&userID)
	_ = tx.QueryRow(ctx, `INSERT INTO organizer_profiles (user_id, organization_name, contact_email, contact_phone, approval_status) VALUES ($1, 'Seq Co', 'seq-org@crowdline.et', '+251911000010', 'APPROVED') RETURNING id`, userID).Scan(&orgID)
	_ = tx.QueryRow(ctx, `INSERT INTO events (organizer_id, name, category, description, start_date, location, capacity, status) VALUES ($1, 'SeqEv1', 'CONCERT', 'd', NOW() + interval '5 days', 'Addis', 100, 'APPROVED') RETURNING id`, orgID).Scan(&ev1ID)
	_ = tx.QueryRow(ctx, `INSERT INTO events (organizer_id, name, category, description, start_date, location, capacity, status) VALUES ($1, 'SeqEv2', 'CONCERT', 'd', NOW() + interval '6 days', 'Addis', 50, 'APPROVED') RETURNING id`, orgID).Scan(&ev2ID)

	if err := tx.QueryRow(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'VIP', 'd', 500.00, 'ETB', 60, TRUE) RETURNING id
	`, ev1ID).Scan(&cat1ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'Regular', 'd', 200.00, 'ETB', 40, TRUE)
	`, ev1ID); err != nil {
		t.Fatal(err)
	}

	// 1. INSERT exceeding capacity
	_, _ = tx.Exec(ctx, `SAVEPOINT sp_seq`)
	_, err = tx.Exec(ctx, `
		INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
		VALUES ($1, 'Overflow', 'd', 100.00, 'ETB', 1, TRUE)
	`, ev1ID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_seq`)

	// 2. UPDATE total_quantity exceeding capacity
	_, err = tx.Exec(ctx, `UPDATE ticket_categories SET total_quantity = 61 WHERE id = $1`, cat1ID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_seq`)

	// 3. UPDATE events.capacity below SUM(total_quantity)
	_, err = tx.Exec(ctx, `UPDATE events SET capacity = 99 WHERE id = $1`, ev1ID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_seq`)

	// 4. UPDATE ticket_categories.event_id moving 60 into ev2 (capacity 50)
	_, err = tx.Exec(ctx, `UPDATE ticket_categories SET event_id = $1 WHERE id = $2`, ev2ID, cat1ID)
	assertPgErrorCode(t, err, "23514")
	_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_seq`)
}

func TestEventCapacityConcurrencyReadCommitted(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	admin := openTestPGXConn(t, dsn)

	suffix := fmt.Sprintf("conc-%d", time.Now().UnixNano())
	userID, orgID := seedOrganizerFixture(t, ctx, admin, suffix)

	var createdEvents []string
	t.Cleanup(func() {
		cleanCtx := context.Background()
		for _, evID := range createdEvents {
			_, _ = admin.Exec(cleanCtx, `DELETE FROM ticket_categories WHERE event_id = $1`, evID)
			_, _ = admin.Exec(cleanCtx, `DELETE FROM events WHERE id = $1`, evID)
		}
		_, _ = admin.Exec(cleanCtx, `DELETE FROM organizer_profiles WHERE id = $1`, orgID)
		_, _ = admin.Exec(cleanCtx, `DELETE FROM users WHERE id = $1`, userID)
	})

	t.Run("CanonicalLockOrderConcurrentCreateCategory", func(t *testing.T) {
		evID := seedEventFixture(t, ctx, admin, orgID, "Conc1-"+suffix, 100)
		createdEvents = append(createdEvents, evID)

		c1 := openTestPGXConn(t, dsn)
		c2 := openTestPGXConn(t, dsn)

		startBarrier := make(chan struct{})
		results := make(chan error, 2)
		var wg sync.WaitGroup
		wg.Add(2)

		worker := func(conn *pgx.Conn, catName string) {
			defer wg.Done()
			<-startBarrier

			tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				results <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()

			var capVal int
			if err := tx.QueryRow(ctx, `SELECT capacity FROM events WHERE id = $1 FOR UPDATE`, evID).Scan(&capVal); err != nil {
				results <- err
				return
			}
			time.Sleep(25 * time.Millisecond)

			if _, err := tx.Exec(ctx, `
				INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
				VALUES ($1, $2, 'desc', 100.00, 'ETB', 60, TRUE)
			`, evID, catName); err != nil {
				results <- err
				return
			}
			results <- tx.Commit(ctx)
		}

		go worker(c1, "CatA")
		go worker(c2, "CatB")
		close(startBarrier)
		wg.Wait()
		close(results)

		var successes int
		var errs []error
		for r := range results {
			if r == nil {
				successes++
			} else {
				errs = append(errs, r)
			}
		}
		if successes != 1 || len(errs) != 1 {
			t.Fatalf("expected 1 commit and 1 rejection, got successes=%d errs=%v", successes, errs)
		}
		assertPgErrorCode(t, errs[0], "23514")
		verifyCommittedCapacityInvariant(t, ctx, admin, evID)
	})

	t.Run("RawTriggerConcurrentInserts", func(t *testing.T) {
		evID := seedEventFixture(t, ctx, admin, orgID, "Conc2-"+suffix, 100)
		createdEvents = append(createdEvents, evID)

		c1 := openTestPGXConn(t, dsn)
		c2 := openTestPGXConn(t, dsn)

		tx1, err := c1.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx1.Rollback(ctx) }()

		if _, err := tx1.Exec(ctx, `
			INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
			VALUES ($1, 'Raw1', 'desc', 100.00, 'ETB', 60, TRUE)
		`, evID); err != nil {
			t.Fatal(err)
		}

		tx2Started := make(chan struct{})
		tx2Done := make(chan error, 1)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx2, err := c2.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				tx2Done <- err
				return
			}
			defer func() { _ = tx2.Rollback(ctx) }()
			close(tx2Started)

			_, err = tx2.Exec(ctx, `
				INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
				VALUES ($1, 'Raw2', 'desc', 100.00, 'ETB', 60, TRUE)
			`, evID)
			if err != nil {
				tx2Done <- err
				return
			}
			tx2Done <- tx2.Commit(ctx)
		}()

		<-tx2Started
		time.Sleep(100 * time.Millisecond)

		if err := tx1.Commit(ctx); err != nil {
			wg.Wait()
			t.Fatalf("commit tx1: %v", err)
		}

		wg.Wait()
		assertPgErrorCode(t, <-tx2Done, "23514")
		verifyCommittedCapacityInvariant(t, ctx, admin, evID)
	})

	t.Run("ConcurrentUpdateCategoryAcrossTwoCategories", func(t *testing.T) {
		evID := seedEventFixture(t, ctx, admin, orgID, "Conc3-"+suffix, 100)
		createdEvents = append(createdEvents, evID)

		var catA, catB string
		_ = admin.QueryRow(ctx, `
			INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
			VALUES ($1, 'UpdA', 'd', 100.00, 'ETB', 40, TRUE) RETURNING id
		`, evID).Scan(&catA)
		_ = admin.QueryRow(ctx, `
			INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
			VALUES ($1, 'UpdB', 'd', 100.00, 'ETB', 40, TRUE) RETURNING id
		`, evID).Scan(&catB)

		c1 := openTestPGXConn(t, dsn)
		c2 := openTestPGXConn(t, dsn)

		startBarrier := make(chan struct{})
		results := make(chan error, 2)
		var wg sync.WaitGroup
		wg.Add(2)

		worker := func(conn *pgx.Conn, catID string) {
			defer wg.Done()
			<-startBarrier

			tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				results <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()

			var capVal int
			if err := tx.QueryRow(ctx, `SELECT capacity FROM events WHERE id = $1 FOR UPDATE`, evID).Scan(&capVal); err != nil {
				results <- err
				return
			}
			time.Sleep(25 * time.Millisecond)

			if _, err := tx.Exec(ctx, `UPDATE ticket_categories SET total_quantity = 55 WHERE id = $1`, catID); err != nil {
				results <- err
				return
			}
			results <- tx.Commit(ctx)
		}

		go worker(c1, catA)
		go worker(c2, catB)
		close(startBarrier)
		wg.Wait()
		close(results)

		var successes int
		var errs []error
		for r := range results {
			if r == nil {
				successes++
			} else {
				errs = append(errs, r)
			}
		}
		if successes != 1 || len(errs) != 1 {
			t.Fatalf("expected 1 commit and 1 rejection, got successes=%d errs=%v", successes, errs)
		}
		assertPgErrorCode(t, errs[0], "23514")
		verifyCommittedCapacityInvariant(t, ctx, admin, evID)
	})

	t.Run("UpdateEventCapacityRacingWithCreateCategory", func(t *testing.T) {
		evID := seedEventFixture(t, ctx, admin, orgID, "Conc4-"+suffix, 100)
		createdEvents = append(createdEvents, evID)

		if _, err := admin.Exec(ctx, `
			INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
			VALUES ($1, 'Base40', 'd', 100.00, 'ETB', 40, TRUE)
		`, evID); err != nil {
			t.Fatal(err)
		}

		c1 := openTestPGXConn(t, dsn)
		c2 := openTestPGXConn(t, dsn)

		tx1, err := c1.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx1.Rollback(ctx) }()

		if _, err := tx1.Exec(ctx, `UPDATE events SET capacity = 60 WHERE id = $1`, evID); err != nil {
			t.Fatal(err)
		}

		tx2Started := make(chan struct{})
		tx2Done := make(chan error, 1)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx2, err := c2.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				tx2Done <- err
				return
			}
			defer func() { _ = tx2.Rollback(ctx) }()
			close(tx2Started)

			var capVal int
			if err := tx2.QueryRow(ctx, `SELECT capacity FROM events WHERE id = $1 FOR UPDATE`, evID).Scan(&capVal); err != nil {
				tx2Done <- err
				return
			}
			_, err = tx2.Exec(ctx, `
				INSERT INTO ticket_categories (event_id, name, description, price, currency, total_quantity, is_active)
				VALUES ($1, 'Race30', 'd', 100.00, 'ETB', 30, TRUE)
			`, evID)
			if err != nil {
				tx2Done <- err
				return
			}
			tx2Done <- tx2.Commit(ctx)
		}()

		<-tx2Started
		time.Sleep(100 * time.Millisecond)

		if err := tx1.Commit(ctx); err != nil {
			wg.Wait()
			t.Fatalf("commit tx1: %v", err)
		}

		wg.Wait()
		assertPgErrorCode(t, <-tx2Done, "23514")
		verifyCommittedCapacityInvariant(t, ctx, admin, evID)
	})
}

package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"

	"gorm.io/gorm"
)

func setupTransactionTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}

	// Integration tests must use the separate test database.
	parsedURL.Path = "/daftech_test"

	db, err := Connect(
		context.Background(),
		parsedURL.String(),
		PoolConfig{
			MaxOpenConns:           5,
			MaxIdleConns:           2,
			ConnMaxLifetimeMinutes: 30,
			ConnMaxIdleTimeMinutes: 5,
		},
	)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQL database: %v", err)
	}

	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	err = db.Exec(`
		CREATE TABLE IF NOT EXISTS transaction_test_records (
			id TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)
	`).Error
	if err != nil {
		t.Fatalf("create test table: %v", err)
	}

	err = db.Exec("DELETE FROM transaction_test_records").Error
	if err != nil {
		t.Fatalf("clean test table: %v", err)
	}

	return db
}

func TestTransactionCommit(t *testing.T) {
	db := setupTransactionTestDB(t)
	manager := NewTransactionManager(db)

	err := manager.WithinTransaction(
		context.Background(),
		func(ctx context.Context) error {
			txDB := DBFromContext(ctx, db)

			return txDB.Exec(
				"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
				"commit-test",
				"saved",
			).Error
		},
	)

	if err != nil {
		t.Fatalf("transaction failed: %v", err)
	}

	var count int64
	err = db.Model(&struct {
		ID    string
		Value string
	}{}).
		Table("transaction_test_records").
		Where("id = ?", "commit-test").
		Count(&count).Error

	if err != nil {
		t.Fatalf("check committed record: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected 1 committed record, got %d", count)
	}
}

func TestTransactionRollback(t *testing.T) {
	db := setupTransactionTestDB(t)
	manager := NewTransactionManager(db)

	expectedErr := errors.New("simulated failure")

	err := manager.WithinTransaction(
		context.Background(),
		func(ctx context.Context) error {
			txDB := DBFromContext(ctx, db)

			if err := txDB.Exec(
				"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
				"rollback-test",
				"should not remain",
			).Error; err != nil {
				return err
			}

			return expectedErr
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected simulated failure, got %v", err)
	}

	var count int64
	err = db.Table("transaction_test_records").
		Where("id = ?", "rollback-test").
		Count(&count).Error

	if err != nil {
		t.Fatalf("check rolled-back record: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected 0 records after rollback, got %d", count)
	}
}

func TestTransactionPanicRollback(t *testing.T) {
	db := setupTransactionTestDB(t)
	manager := NewTransactionManager(db)

	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected transaction callback to panic")
			}
		}()

		_ = manager.WithinTransaction(
			context.Background(),
			func(ctx context.Context) error {
				txDB := DBFromContext(ctx, db)

				if err := txDB.Exec(
					"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
					"panic-test",
					"should not remain",
				).Error; err != nil {
					return err
				}

				panic("simulated panic")
			},
		)
	}()

	var count int64
	err := db.Table("transaction_test_records").
		Where("id = ?", "panic-test").
		Count(&count).Error

	if err != nil {
		t.Fatalf("check rolled-back record: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected 0 records after panic rollback, got %d", count)
	}
}

func TestWithinTransactionNestedReusesContextTx(t *testing.T) {
	sentinelTx := &gorm.DB{
		Config:    &gorm.Config{},
		Statement: &gorm.Statement{},
	}
	sentinelDefault := &gorm.DB{}
	manager := NewTransactionManager(nil)

	ctx := context.WithValue(context.Background(), transactionContextKey{}, sentinelTx)

	var innerCalled bool
	var resolvedDB *gorm.DB

	err := manager.WithinTransaction(ctx, func(innerCtx context.Context) error {
		innerCalled = true
		resolvedDB = DBFromContext(innerCtx, sentinelDefault)

		if resolvedDB == nil || resolvedDB == sentinelDefault {
			t.Fatal("expected DBFromContext to resolve ambient transaction, not defaultDB")
		}

		if resolvedDB.Statement == nil || resolvedDB.Statement.Context != innerCtx {
			t.Fatal("expected resolved transaction DB to carry innerCtx")
		}

		return nil
	})
	if err != nil {
		t.Fatalf("expected nil error from nested transaction reuse, got %v", err)
	}

	if !innerCalled {
		t.Fatal("expected nested callback to be executed")
	}
}

func TestWithinTransactionNestedPropagatesErrorAndPanic(t *testing.T) {
	sentinelTx := &gorm.DB{}
	manager := NewTransactionManager(nil)
	ctx := context.WithValue(context.Background(), transactionContextKey{}, sentinelTx)

	expectedErr := errors.New("nested failure")
	err := manager.WithinTransaction(ctx, func(context.Context) error {
		return expectedErr
	})
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected nested error %v, got %v", expectedErr, err)
	}

	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("expected panic to propagate from nested transaction")
		}
	}()

	_ = manager.WithinTransaction(ctx, func(context.Context) error {
		panic("nested panic")
	})
}

func TestWithinTransactionRespectsCancelledContext(t *testing.T) {
	manager := NewTransactionManager(nil)

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	err := manager.WithinTransaction(cancelledCtx, func(context.Context) error {
		called = true
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on top-level call, got %v", err)
	}
	if called {
		t.Fatal("callback must not run when context is already cancelled")
	}

	nestedCancelledCtx := context.WithValue(cancelledCtx, transactionContextKey{}, &gorm.DB{})
	err = manager.WithinTransaction(nestedCancelledCtx, func(context.Context) error {
		called = true
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on nested call, got %v", err)
	}
	if called {
		t.Fatal("nested callback must not run when context is already cancelled")
	}
}

func TestWithinTransactionNilGuards(t *testing.T) {
	manager := NewTransactionManager(nil)

	if err := manager.WithinTransaction(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil callback")
	}

	if err := manager.WithinTransaction(nil, func(context.Context) error { return nil }); err == nil {
		t.Fatal("expected error for nil context")
	}

	if err := manager.WithinTransaction(context.Background(), func(context.Context) error { return nil }); err == nil {
		t.Fatal("expected error when transaction manager DB is nil")
	}
}

func TestNestedTransactionCommit(t *testing.T) {
	db := setupTransactionTestDB(t)
	manager := NewTransactionManager(db)

	err := manager.WithinTransaction(context.Background(), func(outerCtx context.Context) error {
		if err := DBFromContext(outerCtx, db).Exec(
			"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
			"nested-outer",
			"outer",
		).Error; err != nil {
			return err
		}

		return manager.WithinTransaction(outerCtx, func(innerCtx context.Context) error {
			return DBFromContext(innerCtx, db).Exec(
				"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
				"nested-inner",
				"inner",
			).Error
		})
	})
	if err != nil {
		t.Fatalf("nested transaction commit failed: %v", err)
	}

	var count int64
	if err := db.Table("transaction_test_records").
		Where("id IN ?", []string{"nested-outer", "nested-inner"}).
		Count(&count).Error; err != nil {
		t.Fatalf("count nested committed records: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 committed records, got %d", count)
	}
}

func TestNestedTransactionErrorRollsBackOuter(t *testing.T) {
	db := setupTransactionTestDB(t)
	manager := NewTransactionManager(db)
	expectedErr := errors.New("inner failure")

	err := manager.WithinTransaction(context.Background(), func(outerCtx context.Context) error {
		if err := DBFromContext(outerCtx, db).Exec(
			"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
			"nested-rb-outer",
			"outer",
		).Error; err != nil {
			return err
		}

		return manager.WithinTransaction(outerCtx, func(innerCtx context.Context) error {
			if err := DBFromContext(innerCtx, db).Exec(
				"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
				"nested-rb-inner",
				"inner",
			).Error; err != nil {
				return err
			}

			return expectedErr
		})
	})
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	var count int64
	if err := db.Table("transaction_test_records").
		Where("id IN ?", []string{"nested-rb-outer", "nested-rb-inner"}).
		Count(&count).Error; err != nil {
		t.Fatalf("count rolled-back records: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 records after nested rollback, got %d", count)
	}
}

func TestNestedTransactionPanicRollsBackOuter(t *testing.T) {
	db := setupTransactionTestDB(t)
	manager := NewTransactionManager(db)

	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected nested panic to propagate")
			}
		}()

		_ = manager.WithinTransaction(context.Background(), func(outerCtx context.Context) error {
			if err := DBFromContext(outerCtx, db).Exec(
				"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
				"nested-panic-outer",
				"outer",
			).Error; err != nil {
				return err
			}

			return manager.WithinTransaction(outerCtx, func(innerCtx context.Context) error {
				if err := DBFromContext(innerCtx, db).Exec(
					"INSERT INTO transaction_test_records (id, value) VALUES (?, ?)",
					"nested-panic-inner",
					"inner",
				).Error; err != nil {
					return err
				}

				panic("simulated nested panic")
			})
		})
	}()

	var count int64
	if err := db.Table("transaction_test_records").
		Where("id IN ?", []string{"nested-panic-outer", "nested-panic-inner"}).
		Count(&count).Error; err != nil {
		t.Fatalf("count records after nested panic: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 records after nested panic rollback, got %d", count)
	}
}

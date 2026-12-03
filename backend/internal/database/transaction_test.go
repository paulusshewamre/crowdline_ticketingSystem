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

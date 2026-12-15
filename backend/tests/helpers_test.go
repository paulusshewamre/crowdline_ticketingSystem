package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func validateSafeTestDSN(rawDSN string) (string, error) {
	if strings.TrimSpace(rawDSN) == "" {
		return "", errors.New("TEST_DATABASE_URL is empty")
	}

	parsedURL, err := url.Parse(rawDSN)
	if err != nil {
		return "", fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}

	if parsedURL.Scheme != "postgres" && parsedURL.Scheme != "postgresql" {
		return "", fmt.Errorf("TEST_DATABASE_URL scheme must be postgres or postgresql, got %q", parsedURL.Scheme)
	}

	if parsedURL.Hostname() != "127.0.0.1" {
		return "", fmt.Errorf("TEST_DATABASE_URL host must be 127.0.0.1, got %q", parsedURL.Hostname())
	}

	if parsedURL.Port() != "15432" {
		return "", fmt.Errorf("TEST_DATABASE_URL port must be 15432, got %q", parsedURL.Port())
	}

	dbName := strings.TrimPrefix(parsedURL.Path, "/")
	if dbName != "crowdline_isolated_test" {
		return "", fmt.Errorf("TEST_DATABASE_URL database must be crowdline_isolated_test, got %q", dbName)
	}

	return parsedURL.String(), nil
}

func requireSafeTestDSN(t *testing.T) string {
	t.Helper()

	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	safeDSN, err := validateSafeTestDSN(raw)
	if err != nil {
		t.Fatalf("unsafe TEST_DATABASE_URL rejected: %v", err)
	}

	return safeDSN
}

func openTestSQLDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx sql.DB: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	return db
}

func openTestPGXConn(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pgx: %v", err)
	}

	t.Cleanup(func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer closeCancel()
		_ = conn.Close(closeCtx)
	})

	return conn
}

func newTestMigrator(t *testing.T, dsn string) *migrate.Migrate {
	t.Helper()

	migrationsDir, err := filepath.Abs(filepath.Join("..", "migrations"))
	if err != nil {
		t.Fatalf("resolve migrations directory: %v", err)
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse DSN for migrate: %v", err)
	}
	parsed.Scheme = "pgx5"

	m, err := migrate.New("file://"+migrationsDir, parsed.String())
	if err != nil {
		t.Fatalf("create migrate instance: %v", err)
	}

	t.Cleanup(func() {
		srcErr, dbErr := m.Close()
		if srcErr != nil {
			t.Errorf("close migrate source: %v", srcErr)
		}
		if dbErr != nil {
			t.Errorf("close migrate database: %v", dbErr)
		}
	})

	return m
}

func assertPgErrorCode(t *testing.T, err error, expectedCode string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected PostgreSQL error %s, got nil", expectedCode)
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected *pgconn.PgError (%s), got %T: %v", expectedCode, err, err)
	}

	if pgErr.Code == "40P01" && expectedCode != "40P01" {
		t.Fatalf("unexpected PostgreSQL deadlock (40P01): %s", pgErr.Message)
	}

	if pgErr.Code != expectedCode {
		t.Fatalf("expected SQLSTATE %s, got %s (%s)", expectedCode, pgErr.Code, pgErr.Message)
	}
}

func TestSafeTestDSNAllowlist(t *testing.T) {
	valid := "postgres://crowdline:pass@127.0.0.1:15432/crowdline_isolated_test?sslmode=disable"
	if _, err := validateSafeTestDSN(valid); err != nil {
		t.Fatalf("expected valid isolated DSN to pass, got %v", err)
	}

	rejected := []string{
		"",
		"postgres://crowdline:pass@localhost:5432/crowdline_dev?sslmode=disable",
		"postgres://crowdline:pass@127.0.0.1:5432/crowdline_isolated_test?sslmode=disable",
		"postgres://crowdline:pass@localhost:15432/crowdline_isolated_test?sslmode=disable",
		"postgres://crowdline:pass@127.0.0.1:15432/crowdline_dev?sslmode=disable",
		"postgres://crowdline:pass@127.0.0.1:15432/crowdline_test?sslmode=disable",
		"postgres://crowdline:pass@127.0.0.1:15432/crowdline_migration_verify?sslmode=disable",
		"postgres://crowdline:pass@127.0.0.1:15432/postgres?sslmode=disable",
	}

	for _, dsn := range rejected {
		if _, err := validateSafeTestDSN(dsn); err == nil {
			t.Fatalf("expected unsafe DSN %q to be rejected", dsn)
		}
	}
}

package handlers

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type stubConnector struct {
	pingErr error
}

func (c stubConnector) Connect(context.Context) (driver.Conn, error) {
	return stubConn{pingErr: c.pingErr}, nil
}

func (c stubConnector) Driver() driver.Driver {
	return stubDriver{}
}

type stubDriver struct{}

func (stubDriver) Open(string) (driver.Conn, error) {
	return stubConn{}, nil
}

type stubConn struct {
	pingErr error
}

func (stubConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (stubConn) Close() error                        { return nil }
func (stubConn) Begin() (driver.Tx, error)           { return nil, nil }
func (c stubConn) Ping(context.Context) error        { return c.pingErr }

func newStubGormDB(t *testing.T, pingErr error) *gorm.DB {
	t.Helper()

	sqlDB := sql.OpenDB(stubConnector{pingErr: pingErr})
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	db, err := gorm.Open(
		postgres.New(postgres.Config{
			Conn:                 sqlDB,
			PreferSimpleProtocol: true,
		}),
		&gorm.Config{
			DisableAutomaticPing: true,
			Logger:               gormlogger.Discard,
		},
	)
	if err != nil {
		t.Fatalf("open stub gorm DB: %v", err)
	}

	return db
}

func TestHealthCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("returns 200 OK envelope when database ping succeeds", func(t *testing.T) {
		db := newStubGormDB(t, nil)

		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/health", nil)

		HealthCheck(db)(ctx)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid JSON response: %v", err)
		}

		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data object in response, got %v", resp)
		}
		if data["status"] != "ok" {
			t.Fatalf("expected status ok, got %v", data["status"])
		}
	})

	t.Run("returns 503 error envelope when database ping fails", func(t *testing.T) {
		db := newStubGormDB(t, errors.New("connection refused"))

		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/health", nil)
		ctx.Set("request_id", "req-health-503")

		HealthCheck(db)(ctx)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected status 503, got %d", rec.Code)
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid JSON response: %v", err)
		}

		errBody, ok := resp["error"].(map[string]any)
		if !ok {
			t.Fatalf("expected error object in response, got %v", resp)
		}
		if errBody["code"] != "DATABASE_UNAVAILABLE" {
			t.Fatalf("expected DATABASE_UNAVAILABLE, got %v", errBody["code"])
		}
		if errBody["message"] != "Database is unavailable" {
			t.Fatalf("expected standard message, got %v", errBody["message"])
		}
		if resp["request_id"] != "req-health-503" {
			t.Fatalf("expected request_id req-health-503, got %v", resp["request_id"])
		}
	})

	t.Run("returns 503 safely without panicking when db is nil", func(t *testing.T) {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/health", nil)
		ctx.Set("request_id", "req-health-nil")

		HealthCheck(nil)(ctx)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected status 503, got %d", rec.Code)
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid JSON response: %v", err)
		}

		errBody, ok := resp["error"].(map[string]any)
		if !ok {
			t.Fatalf("expected error object in response, got %v", resp)
		}
		if errBody["code"] != "DATABASE_UNAVAILABLE" {
			t.Fatalf("expected DATABASE_UNAVAILABLE, got %v", errBody["code"])
		}
		if resp["request_id"] != "req-health-nil" {
			t.Fatalf("expected request_id req-health-nil, got %v", resp["request_id"])
		}
	})
}

package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestRequestLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("logs structured access fields without sensitive headers or bodies", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set("request_id", "req-abc-123")
			c.Set("user_id", "user-uuid-456")
			c.Next()
		})
		router.Use(RequestLogger(logger))
		router.POST("/api/v1/auth/login", func(c *gin.Context) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid"})
		})

		reqBody := `{"email":"user@crowdline.et","password":"super-secret-password"}`
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/auth/login?token=query-secret-token",
			strings.NewReader(reqBody),
		)
		req.Header.Set("Authorization", "Bearer top-secret-jwt")
		req.Header.Set("Cookie", "refresh_token=super-secret-cookie")
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected status 401, got %d", rec.Code)
		}

		rawLog := logBuf.String()
		for _, leaked := range []string{
			"top-secret-jwt",
			"super-secret-cookie",
			"super-secret-password",
			"query-secret-token",
		} {
			if strings.Contains(rawLog, leaked) {
				t.Fatalf("access log leaked sensitive value %q: %s", leaked, rawLog)
			}
		}

		var entry map[string]any
		if err := json.Unmarshal(logBuf.Bytes(), &entry); err != nil {
			t.Fatalf("expected valid JSON log output, got %v (%s)", err, rawLog)
		}

		if entry["level"] != "WARN" {
			t.Fatalf("expected WARN level for 401 response, got %v", entry["level"])
		}
		if entry["request_id"] != "req-abc-123" {
			t.Fatalf("expected request_id req-abc-123, got %v", entry["request_id"])
		}
		if entry["user_id"] != "user-uuid-456" {
			t.Fatalf("expected user_id user-uuid-456, got %v", entry["user_id"])
		}
		if entry["method"] != http.MethodPost {
			t.Fatalf("expected method POST, got %v", entry["method"])
		}
		if entry["path"] != "/api/v1/auth/login" {
			t.Fatalf("expected path /api/v1/auth/login, got %v", entry["path"])
		}
		if entry["status"] != float64(http.StatusUnauthorized) {
			t.Fatalf("expected status 401, got %v", entry["status"])
		}
		if _, ok := entry["latency_ms"]; !ok {
			t.Fatal("expected latency_ms field in access log")
		}
		if _, ok := entry["duration"]; !ok {
			t.Fatal("expected duration field in access log")
		}
	})

	t.Run("handles 200 INFO and 500 ERROR levels and nil logger safely", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

		router := gin.New()
		router.Use(RequestLogger(logger))
		router.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
		router.GET("/err", func(c *gin.Context) { c.Status(http.StatusInternalServerError) })

		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok", nil))
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/err", nil))

		lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 log lines, got %d", len(lines))
		}

		var first, second map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
			t.Fatal(err)
		}
		if first["level"] != "INFO" {
			t.Fatalf("expected INFO for 200, got %v", first["level"])
		}
		if second["level"] != "ERROR" {
			t.Fatalf("expected ERROR for 500, got %v", second["level"])
		}

		nilRouter := gin.New()
		nilRouter.Use(RequestLogger(nil))
		nilRouter.GET("/nil", func(c *gin.Context) { c.Status(http.StatusNoContent) })
		rec := httptest.NewRecorder()
		nilRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nil", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 with nil logger, got %d", rec.Code)
		}
	})

	t.Run("logs authenticated user_id from ContextKeyUserID", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
		authUID := uuid.New()

		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set("request_id", "req-auth-user-1")
			c.Set(ContextKeyUserID, authUID)
			c.Next()
		})
		router.Use(RequestLogger(logger))
		router.GET("/api/v1/auth/me", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}

		var entry map[string]any
		if err := json.Unmarshal(logBuf.Bytes(), &entry); err != nil {
			t.Fatalf("expected valid JSON log output, got %v", err)
		}
		if entry["user_id"] != authUID.String() {
			t.Fatalf("expected user_id %q from ContextKeyUserID, got %v", authUID.String(), entry["user_id"])
		}
	})
}

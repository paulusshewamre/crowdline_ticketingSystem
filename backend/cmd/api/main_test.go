package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDAndRecoveryMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	router, err := newRouter(nil, logger, false)
	if err != nil {
		t.Fatalf("newRouter failed: %v", err)
	}
	router.GET("/panic-test", func(c *gin.Context) {
		panic("secret internal database error")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic-test", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}

	headerReqID := rec.Header().Get("X-Request-ID")
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidRe.MatchString(headerReqID) {
		t.Fatalf("expected valid UUIDv4 X-Request-ID header, got %q", headerReqID)
	}

	body := rec.Body.String()
	if strings.Contains(body, "secret internal database error") {
		t.Fatal("panic response leaked internal panic details")
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if resp["request_id"] != headerReqID {
		t.Fatalf("expected body request_id %q to match header %q", resp["request_id"], headerReqID)
	}

	errBody, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error object in panic response")
	}

	if errBody["code"] != "INTERNAL_ERROR" {
		t.Fatalf("expected INTERNAL_ERROR code, got %v", errBody["code"])
	}

	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON log lines (panic + request log), got %d: %s", len(lines), logBuf.String())
	}

	var sawPanicLog, sawAccessLog bool
	for _, line := range lines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid JSON log line %q: %v", line, err)
		}

		if entry["request_id"] != headerReqID {
			t.Fatalf("expected log request_id %q, got %v", headerReqID, entry["request_id"])
		}

		switch entry["msg"] {
		case "HTTP request panic recovered":
			sawPanicLog = true
		case "HTTP request completed":
			sawAccessLog = true
			if entry["status"] != float64(http.StatusInternalServerError) {
				t.Fatalf("expected status 500 in access log, got %v", entry["status"])
			}
		}
	}

	if !sawPanicLog || !sawAccessLog {
		t.Fatalf("expected both panic log (%v) and access log (%v)", sawPanicLog, sawAccessLog)
	}
}

func TestTrustedProxiesDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router, err := newRouter(nil, nil, false)
	if err != nil {
		t.Fatalf("newRouter failed: %v", err)
	}

	var observedIP string
	router.GET("/client-ip", func(c *gin.Context) {
		observedIP = c.ClientIP()
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "198.51.100.10:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	req.Header.Set("X-Real-IP", "203.0.113.99")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	if observedIP != "198.51.100.10" {
		t.Fatalf("expected RemoteAddr IP 198.51.100.10 when proxies are untrusted, got %q", observedIP)
	}
}

func TestRouterEnforcesDefaultMaxRequestBodySize(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router, err := newRouter(nil, nil, false)
	if err != nil {
		t.Fatalf("newRouter failed: %v", err)
	}
	router.POST("/upload-test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/upload-test", nil)
	req.ContentLength = (12 << 20) + 1
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status 413 for oversized body, got %d", rec.Code)
	}
}

func TestRouterInitializesWithR2WithoutTouchingLocalUploadsDir(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router, err := newRouterWithOptions(RouterOptions{
		AppEnv:            "production",
		JWTSecret:         "test-only-fallback-secret-0123456789abcdef",
		QRHMACSecrets:     "v1:test-only-qr-hmac-secret-0123456789abcdef",
		StorageProvider:   "r2",
		UploadDir:         "/var/task/uploads",
		R2AccountID:       "test-account",
		R2AccessKeyID:     "test-access-key",
		R2SecretAccessKey: "test-secret-key",
		R2BucketName:      "daftech-prod",
		SkyPayMode:        "mock",
	})
	if err != nil {
		t.Fatalf("expected R2 router initialization to succeed without creating /var/task/uploads, got: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code == 0 {
		t.Fatal("expected HTTP response from router")
	}

	// Missing R2 credentials must fail cleanly.
	_, err = newRouterWithOptions(RouterOptions{
		AppEnv:          "production",
		JWTSecret:       "test-only-fallback-secret-0123456789abcdef",
		QRHMACSecrets:   "v1:test-only-qr-hmac-secret-0123456789abcdef",
		StorageProvider: "r2",
		UploadDir:       "/var/task/uploads",
		R2BucketName:    "daftech-prod",
		SkyPayMode:      "mock",
	})
	if err == nil {
		t.Fatal("expected router initialization error when R2 credentials are missing")
	}
}

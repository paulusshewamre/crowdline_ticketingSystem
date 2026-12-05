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

	router := newRouter(nil, logger, false)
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

	var logEntry map[string]any
	if err := json.Unmarshal(logBuf.Bytes(), &logEntry); err != nil {
		t.Fatalf("invalid JSON log entry: %v", err)
	}

	if logEntry["request_id"] != headerReqID {
		t.Fatalf("expected log request_id %q, got %v", headerReqID, logEntry["request_id"])
	}
}

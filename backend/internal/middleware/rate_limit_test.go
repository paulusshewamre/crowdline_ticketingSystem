package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/dto"
)

func TestRateLimiter(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	currentTime := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(3, time.Minute)
	limiter.now = func() time.Time { return currentTime }

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("request_id", "req-rl-1")
		c.Next()
	})
	r.Use(limiter.Middleware())
	r.POST("/auth/login", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	makeReq := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		req.RemoteAddr = ip + ":12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	for i := 0; i < 3; i++ {
		if w := makeReq("192.0.2.10"); w.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, w.Code)
		}
	}

	// 4th request from same IP must hit 429 with standard envelope and Retry-After
	w4 := makeReq("192.0.2.10")
	if w4.Code != http.StatusTooManyRequests {
		t.Fatalf("4th request expected 429, got %d", w4.Code)
	}
	if w4.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
	var errResp dto.ErrorResponse
	if err := json.Unmarshal(w4.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal 429 body: %v", err)
	}
	if errResp.Error.Code != "RATE_LIMIT_EXCEEDED" || errResp.RequestID != "req-rl-1" {
		t.Fatalf("unexpected 429 error envelope: %+v", errResp)
	}

	// Different IP has an independent bucket
	if wOther := makeReq("192.0.2.11"); wOther.Code != http.StatusOK {
		t.Fatalf("different IP expected 200, got %d", wOther.Code)
	}

	// Advance clock by 20s (refills 1 token at 3/min) -> succeeds again
	currentTime = currentTime.Add(20 * time.Second)
	if wRefilled := makeReq("192.0.2.10"); wRefilled.Code != http.StatusOK {
		t.Fatalf("refilled request expected 200, got %d", wRefilled.Code)
	}
}

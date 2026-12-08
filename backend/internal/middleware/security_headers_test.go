package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("HTTP mode sets baseline headers without HSTS", func(t *testing.T) {
		t.Parallel()
		r := gin.New()
		r.Use(SecurityHeaders(false))
		r.GET("/api/v1/test", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
		}
		if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("expected X-Frame-Options=DENY, got %q", got)
		}
		if got := w.Header().Get("Content-Security-Policy"); got != "default-src 'none'; frame-ancestors 'none'" {
			t.Fatalf("unexpected CSP header: %q", got)
		}
		if got := w.Header().Get("Strict-Transport-Security"); got != "" {
			t.Fatalf("expected no HSTS header in HTTP mode, got %q", got)
		}
	})

	t.Run("HTTPS mode sets HSTS and Swagger relaxes CSP", func(t *testing.T) {
		t.Parallel()
		r := gin.New()
		r.Use(SecurityHeaders(true))
		r.GET("/swagger/index.html", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if got := w.Header().Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=31536000") {
			t.Fatalf("expected HSTS header in HTTPS mode, got %q", got)
		}
		if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self'") {
			t.Fatalf("expected Swagger-compatible CSP header, got %q", got)
		}
	})
}

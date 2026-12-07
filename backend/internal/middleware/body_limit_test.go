package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMaxBodySize(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newTestRouter := func(limit int64) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("request_id", "req-body-test")
			c.Next()
		})
		r.Use(MaxBodySize(limit))
		r.POST("/echo", func(c *gin.Context) {
			body, err := io.ReadAll(c.Request.Body)
			if err != nil {
				var maxBytesErr *http.MaxBytesError
				if errors.As(err, &maxBytesErr) {
					c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
						"error": gin.H{"code": "PAYLOAD_TOO_LARGE"},
					})
					return
				}
				c.AbortWithStatus(http.StatusBadRequest)
				return
			}
			c.String(http.StatusOK, "%d", len(body))
		})
		return r
	}

	t.Run("allows body within limit", func(t *testing.T) {
		r := newTestRouter(16)
		req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader("0123456789"))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || rec.Body.String() != "10" {
			t.Fatalf("expected 200 with length 10, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("rejects declared Content-Length exceeding limit with standard envelope", func(t *testing.T) {
		r := newTestRouter(16)
		req := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader(make([]byte, 32)))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413, got %d", rec.Code)
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid JSON response: %v", err)
		}
		if resp["request_id"] != "req-body-test" {
			t.Fatalf("expected request_id req-body-test, got %v", resp["request_id"])
		}
		errBody, ok := resp["error"].(map[string]any)
		if !ok || errBody["code"] != "PAYLOAD_TOO_LARGE" {
			t.Fatalf("expected PAYLOAD_TOO_LARGE error envelope, got %v", resp)
		}
	})

	t.Run("caps unknown-length streaming body via http.MaxBytesReader", func(t *testing.T) {
		r := newTestRouter(16)
		req := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader(make([]byte, 32)))
		req.ContentLength = -1
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413 from MaxBytesReader, got %d", rec.Code)
		}
	})
}

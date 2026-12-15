package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
)

func TestRespondDomainErrorUnsupportedMediaType(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.GET("/upload-check", func(c *gin.Context) {
		c.Set("request_id", "req-415-test")
		RespondDomainError(
			c,
			domain.NewError(
				domain.ErrUnsupportedMediaType,
				"UNSUPPORTED_MEDIA_TYPE",
				"Only PDF, JPEG, and PNG documents are accepted",
				map[string]string{"allowed": ".pdf,.jpg,.jpeg,.png"},
			),
		)
	})

	req := httptest.NewRequest(http.MethodGet, "/upload-check", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 Unsupported Media Type, got %d (%s)", w.Code, w.Body.String())
	}

	var resp dto.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if resp.Error.Code != "UNSUPPORTED_MEDIA_TYPE" {
		t.Fatalf("expected code UNSUPPORTED_MEDIA_TYPE, got %q", resp.Error.Code)
	}
	if resp.RequestID != "req-415-test" {
		t.Fatalf("expected request_id req-415-test, got %q", resp.RequestID)
	}
}

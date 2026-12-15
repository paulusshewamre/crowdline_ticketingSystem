package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
)

func TestRespondDomainError(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantMsg    string
	}{
		{
			name:       "unauthorized sentinel",
			err:        domain.ErrUnauthorized,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "UNAUTHORIZED",
			wantMsg:    "Authentication is required or invalid",
		},
		{
			name:       "forbidden sentinel",
			err:        domain.ErrForbidden,
			wantStatus: http.StatusForbidden,
			wantCode:   "FORBIDDEN",
			wantMsg:    "You do not have permission to perform this action",
		},
		{
			name:       "not found sentinel",
			err:        domain.ErrNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
			wantMsg:    "The requested resource was not found",
		},
		{
			name:       "conflict sentinel",
			err:        domain.ErrConflict,
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
			wantMsg:    "The request conflicts with the current state of the resource",
		},
		{
			name:       "insufficient inventory sentinel",
			err:        domain.ErrInsufficientInventory,
			wantStatus: http.StatusConflict,
			wantCode:   "INSUFFICIENT_INVENTORY",
			wantMsg:    "Requested quantity exceeds available ticket inventory",
		},
		{
			name:       "invalid state transition sentinel",
			err:        domain.ErrInvalidStateTransition,
			wantStatus: http.StatusConflict,
			wantCode:   "INVALID_STATE_TRANSITION",
			wantMsg:    "The requested state transition is not permitted",
		},
		{
			name:       "validation sentinel",
			err:        domain.ErrValidation,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
			wantMsg:    "The request payload or parameters are invalid",
		},
		{
			name:       "semantic rule sentinel",
			err:        domain.ErrSemanticRule,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "SEMANTIC_RULE_VIOLATION",
			wantMsg:    "The request violates a business rule",
		},
		{
			name:       "too many requests sentinel",
			err:        domain.ErrTooManyRequests,
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "RATE_LIMIT_EXCEEDED",
			wantMsg:    "Too many requests; please try again later",
		},
		{
			name:       "max bytes error maps to 413",
			err:        &http.MaxBytesError{Limit: 1024},
			wantStatus: http.StatusRequestEntityTooLarge,
			wantCode:   "PAYLOAD_TOO_LARGE",
			wantMsg:    "Request body exceeds the maximum allowed size",
		},
		{
			name:       "structured domain error preserves custom code and message",
			err:        domain.NewError(domain.ErrConflict, "EMAIL_ALREADY_EXISTS", "Email is already registered", map[string]string{"field": "email"}),
			wantStatus: http.StatusConflict,
			wantCode:   "EMAIL_ALREADY_EXISTS",
			wantMsg:    "Email is already registered",
		},
		{
			name:       "unknown error falls back to 500 without leaking text",
			err:        errors.New("sql: database connection lost"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_ERROR",
			wantMsg:    "An unexpected error occurred",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("request_id", "req-test-123")

			RespondDomainError(c, tc.err)

			if w.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, w.Code)
			}

			var resp dto.ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if resp.Error.Code != tc.wantCode {
				t.Fatalf("expected code %q, got %q", tc.wantCode, resp.Error.Code)
			}
			if resp.Error.Message != tc.wantMsg {
				t.Fatalf("expected message %q, got %q", tc.wantMsg, resp.Error.Message)
			}
			if resp.RequestID != "req-test-123" {
				t.Fatalf("expected request_id req-test-123, got %q", resp.RequestID)
			}
		})
	}
}

package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"daftech/backend/internal/dto"

	"github.com/gin-gonic/gin"
)

func setupResponseTest() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	return ctx, recorder
}

func TestRespondSuccess(t *testing.T) {
	ctx, recorder := setupResponseTest()

	RespondSuccess(ctx, http.StatusOK, gin.H{
		"status": "ok",
	})

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	data, ok := response["data"].(map[string]any)
	if !ok {
		t.Fatal("expected data object in response")
	}

	if data["status"] != "ok" {
		t.Fatalf("expected status 'ok', got %v", data["status"])
	}
}

func TestRespondSuccessWithPagination(t *testing.T) {
	ctx, recorder := setupResponseTest()

	pagination := dto.Pagination{
		Page:       1,
		Limit:      10,
		Total:      25,
		TotalPages: 3,
	}

	RespondSuccessWithPagination(
		ctx,
		http.StatusOK,
		[]string{"event1", "event2"},
		// Convert to the actual DTO type.
		pagination,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	page, ok := response["pagination"].(map[string]any)
	if !ok {
		t.Fatal("expected pagination object in response")
	}

	if page["limit"] != float64(10) {
		t.Fatalf("expected limit 10, got %v", page["limit"])
	}

	if _, exists := page["page_size"]; exists {
		t.Fatal("unexpected legacy page_size field in pagination response")
	}

	if page["total"] != float64(25) {
		t.Fatalf("expected total 25, got %v", page["total"])
	}
}

func TestRespondError(t *testing.T) {
	ctx, recorder := setupResponseTest()

	ctx.Set("request_id", "test-request-123")

	RespondError(
		ctx,
		http.StatusNotFound,
		"NOT_FOUND",
		"Resource not found",
		nil,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	errorBody, ok := response["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error object in response")
	}

	if errorBody["code"] != "NOT_FOUND" {
		t.Fatalf("unexpected error code: %v", errorBody["code"])
	}

	if errorBody["message"] != "Resource not found" {
		t.Fatalf("unexpected error message: %v", errorBody["message"])
	}

	if response["request_id"] != "test-request-123" {
		t.Fatalf("unexpected request ID: %v", response["request_id"])
	}
}

func TestRespondInternalError(t *testing.T) {
	ctx, recorder := setupResponseTest()

	RespondInternalError(ctx)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	errorBody, ok := response["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error object in response")
	}

	if errorBody["code"] != "INTERNAL_ERROR" {
		t.Fatalf("unexpected error code: %v", errorBody["code"])
	}
}

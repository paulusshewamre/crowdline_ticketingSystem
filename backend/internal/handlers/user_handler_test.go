package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/services"
)

// Compile-time check that *services.UserService satisfies handlers.UserService.
var _ UserService = (*services.UserService)(nil)

type stubUserService struct {
	listUsersFn        func(ctx context.Context, query dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error)
	updateUserStatusFn func(ctx context.Context, actorAdminID, targetUserID uuid.UUID, isActive bool, ipAddress string) (dto.UserResponse, error)
}

func (s *stubUserService) ListUsers(ctx context.Context, query dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error) {
	if s.listUsersFn == nil {
		return nil, dto.Pagination{}, errors.New("unexpected ListUsers call")
	}
	return s.listUsersFn(ctx, query)
}

func (s *stubUserService) UpdateUserStatus(ctx context.Context, actorAdminID, targetUserID uuid.UUID, isActive bool, ipAddress string) (dto.UserResponse, error) {
	if s.updateUserStatusFn == nil {
		return dto.UserResponse{}, errors.New("unexpected UpdateUserStatus call")
	}
	return s.updateUserStatusFn(ctx, actorAdminID, targetUserID, isActive, ipAddress)
}

func TestUserHandlerListUsers(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("success passes query filters and returns paginated envelope", func(t *testing.T) {
		t.Parallel()
		var gotQuery dto.AdminUsersQuery
		uID := uuid.New()

		h := NewUserHandler(&stubUserService{
			listUsersFn: func(_ context.Context, query dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error) {
				gotQuery = query
				return []dto.UserResponse{
						{ID: uID, FullName: "Organizer One", Email: "org@crowdline.et", Role: models.RoleOrganizer, IsActive: false},
					}, dto.Pagination{
						Page:       2,
						Limit:      10,
						Total:      11,
						TotalPages: 2,
					}, nil
			},
		})

		r := gin.New()
		r.GET("/api/v1/admin/users", h.ListUsers)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users?role=ORGANIZER&is_active=false&q=org&page=2&limit=10", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d (%s)", w.Code, w.Body.String())
		}
		if gotQuery.Role != "ORGANIZER" || gotQuery.IsActive != "false" || gotQuery.Query != "org" || gotQuery.Page != 2 || gotQuery.Limit != 10 {
			t.Fatalf("unexpected bound query: %+v", gotQuery)
		}

		var resp struct {
			Data       []dto.UserResponse `json:"data"`
			Pagination *dto.Pagination    `json:"pagination"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if len(resp.Data) != 1 || resp.Data[0].ID != uID || resp.Pagination == nil || resp.Pagination.Total != 11 || resp.Pagination.TotalPages != 2 {
			t.Fatalf("unexpected response payload: %+v", resp)
		}
	})

	t.Run("invalid query binding returns 400 without calling service", func(t *testing.T) {
		t.Parallel()
		called := false
		h := NewUserHandler(&stubUserService{
			listUsersFn: func(_ context.Context, _ dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error) {
				called = true
				return nil, dto.Pagination{}, nil
			},
		})

		r := gin.New()
		r.GET("/api/v1/admin/users", h.ListUsers)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users?page=notanint", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest || called {
			t.Fatalf("expected 400 without service call, got code=%d called=%v", w.Code, called)
		}
	})

	t.Run("service validation error propagates cleanly", func(t *testing.T) {
		t.Parallel()
		h := NewUserHandler(&stubUserService{
			listUsersFn: func(_ context.Context, _ dto.AdminUsersQuery) ([]dto.UserResponse, dto.Pagination, error) {
				return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_LIMIT", "Limit must be between 1 and 100", nil)
			},
		})

		r := gin.New()
		r.GET("/api/v1/admin/users", h.ListUsers)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users?limit=101", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", w.Code)
		}
		env := decodeErrorEnvelope(t, w.Body.Bytes())
		if env.Error.Code != "INVALID_LIMIT" {
			t.Fatalf("expected INVALID_LIMIT, got %q", env.Error.Code)
		}
	})
}

func TestUserHandlerUpdateUserStatus(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	adminID := uuid.New()
	targetID := uuid.New()

	t.Run("is_active true and explicit false pass exact arguments", func(t *testing.T) {
		t.Parallel()
		for _, wantActive := range []bool{true, false} {
			activeVal := wantActive
			body := `{"is_active":true}`
			if !activeVal {
				body = `{"is_active":false}`
			}

			var gotActor, gotTarget uuid.UUID
			var gotActive bool
			var gotIP string

			h := NewUserHandler(&stubUserService{
				updateUserStatusFn: func(_ context.Context, actor, target uuid.UUID, isActive bool, ip string) (dto.UserResponse, error) {
					gotActor = actor
					gotTarget = target
					gotActive = isActive
					gotIP = ip
					return dto.UserResponse{ID: target, IsActive: isActive, Role: models.RoleCustomer}, nil
				},
			})

			r := gin.New()
			r.PATCH("/api/v1/admin/users/:id/status", func(c *gin.Context) {
				c.Set(middleware.ContextKeyUserID, adminID)
				h.UpdateUserStatus(c)
			})

			req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+targetID.String()+"/status", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = "198.51.100.30:8080"
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("is_active=%v: expected 200 OK, got %d (%s)", activeVal, w.Code, w.Body.String())
			}
			if gotActor != adminID || gotTarget != targetID || gotActive != activeVal || gotIP != "198.51.100.30" {
				t.Fatalf("unexpected args: actor=%s target=%s active=%v ip=%q", gotActor, gotTarget, gotActive, gotIP)
			}
		}
	})

	t.Run("missing, null, or malformed is_active payload returns 400 without panic or service call", func(t *testing.T) {
		t.Parallel()

		invalidPayloads := []struct {
			name string
			body string
		}{
			{name: "missing is_active", body: `{}`},
			{name: "null is_active", body: `{"is_active":null}`},
			{name: "malformed JSON", body: `{"is_active":`},
			{name: "wrong type string", body: `{"is_active":"false"}`},
		}

		for _, tc := range invalidPayloads {
			c := tc
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				called := false
				h := NewUserHandler(&stubUserService{
					updateUserStatusFn: func(_ context.Context, _, _ uuid.UUID, _ bool, _ string) (dto.UserResponse, error) {
						called = true
						return dto.UserResponse{}, nil
					},
				})

				r := gin.New()
				r.PATCH("/api/v1/admin/users/:id/status", func(c *gin.Context) {
					c.Set(middleware.ContextKeyUserID, adminID)
					h.UpdateUserStatus(c)
				})

				req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+targetID.String()+"/status", strings.NewReader(c.body))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)

				if w.Code != http.StatusBadRequest {
					t.Fatalf("%s: expected 400 Bad Request, got %d (%s)", c.name, w.Code, w.Body.String())
				}
				if called {
					t.Fatalf("%s: service must not be called", c.name)
				}
			})
		}
	})

	t.Run("invalid target UUID returns 400 without calling service", func(t *testing.T) {
		t.Parallel()
		for _, badID := range []string{"not-a-uuid", uuid.Nil.String()} {
			called := false
			h := NewUserHandler(&stubUserService{
				updateUserStatusFn: func(_ context.Context, _, _ uuid.UUID, _ bool, _ string) (dto.UserResponse, error) {
					called = true
					return dto.UserResponse{}, nil
				},
			})

			r := gin.New()
			r.PATCH("/api/v1/admin/users/:id/status", func(c *gin.Context) {
				c.Set(middleware.ContextKeyUserID, adminID)
				h.UpdateUserStatus(c)
			})

			req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+badID+"/status", strings.NewReader(`{"is_active":false}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusBadRequest || called {
				t.Fatalf("badID=%q: expected 400 without service call, got code=%d called=%v", badID, w.Code, called)
			}
		}
	})

	t.Run("missing auth context returns 401", func(t *testing.T) {
		t.Parallel()
		h := NewUserHandler(&stubUserService{})

		r := gin.New()
		r.PATCH("/api/v1/admin/users/:id/status", h.UpdateUserStatus)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+targetID.String()+"/status", strings.NewReader(`{"is_active":false}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", w.Code)
		}
	})

	t.Run("service domain and internal error propagation", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name       string
			err        error
			wantStatus int
			wantCode   string
		}{
			{
				name:       "self deactivation forbidden",
				err:        domain.NewError(domain.ErrForbidden, "SELF_DEACTIVATION_FORBIDDEN", "Administrators cannot deactivate their own account", nil),
				wantStatus: http.StatusForbidden,
				wantCode:   "SELF_DEACTIVATION_FORBIDDEN",
			},
			{
				name:       "target user not found",
				err:        domain.NewError(domain.ErrNotFound, "USER_NOT_FOUND", "The requested user was not found", nil),
				wantStatus: http.StatusNotFound,
				wantCode:   "USER_NOT_FOUND",
			},
			{
				name:       "unexpected internal error",
				err:        errors.New("db connection dropped"),
				wantStatus: http.StatusInternalServerError,
				wantCode:   "INTERNAL_ERROR",
			},
		}

		for _, tc := range cases {
			c := tc
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				h := NewUserHandler(&stubUserService{
					updateUserStatusFn: func(_ context.Context, _, _ uuid.UUID, _ bool, _ string) (dto.UserResponse, error) {
						return dto.UserResponse{}, c.err
					},
				})

				r := gin.New()
				r.PATCH("/api/v1/admin/users/:id/status", func(c *gin.Context) {
					c.Set(middleware.ContextKeyUserID, adminID)
					h.UpdateUserStatus(c)
				})

				req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+targetID.String()+"/status", strings.NewReader(`{"is_active":false}`))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)

				if w.Code != c.wantStatus {
					t.Fatalf("expected status %d, got %d", c.wantStatus, w.Code)
				}
				env := decodeErrorEnvelope(t, w.Body.Bytes())
				if env.Error.Code != c.wantCode {
					t.Fatalf("expected code %q, got %q", c.wantCode, env.Error.Code)
				}
			})
		}
	})
}

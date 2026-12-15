package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/services"
	"crowdline/backend/internal/utils"
)

// Compile-time check that *services.AuthService satisfies handlers.AuthService.
var _ AuthService = (*services.AuthService)(nil)

type stubAuthService struct {
	registerFn func(ctx context.Context, req dto.RegisterRequest, ipAddress string) (dto.UserResponse, error)
	loginFn    func(ctx context.Context, req dto.LoginRequest, ipAddress string) (dto.AuthSessionResult, error)
	refreshFn  func(ctx context.Context, rawRefreshToken string, ipAddress string) (dto.RefreshSessionResult, error)
	logoutFn   func(ctx context.Context, rawRefreshToken string, actorUserID *uuid.UUID, ipAddress string) error
	getMeFn    func(ctx context.Context, userID uuid.UUID) (dto.UserResponse, error)
	updateMeFn func(ctx context.Context, userID uuid.UUID, req dto.UpdateMeRequest, ipAddress string) (dto.UserResponse, error)
}

func (s *stubAuthService) Register(ctx context.Context, req dto.RegisterRequest, ipAddress string) (dto.UserResponse, error) {
	if s.registerFn == nil {
		return dto.UserResponse{}, errors.New("unexpected Register call")
	}
	return s.registerFn(ctx, req, ipAddress)
}

func (s *stubAuthService) Login(ctx context.Context, req dto.LoginRequest, ipAddress string) (dto.AuthSessionResult, error) {
	if s.loginFn == nil {
		return dto.AuthSessionResult{}, errors.New("unexpected Login call")
	}
	return s.loginFn(ctx, req, ipAddress)
}

func (s *stubAuthService) Refresh(ctx context.Context, rawRefreshToken string, ipAddress string) (dto.RefreshSessionResult, error) {
	if s.refreshFn == nil {
		return dto.RefreshSessionResult{}, errors.New("unexpected Refresh call")
	}
	return s.refreshFn(ctx, rawRefreshToken, ipAddress)
}

func (s *stubAuthService) Logout(ctx context.Context, rawRefreshToken string, actorUserID *uuid.UUID, ipAddress string) error {
	if s.logoutFn == nil {
		return errors.New("unexpected Logout call")
	}
	return s.logoutFn(ctx, rawRefreshToken, actorUserID, ipAddress)
}

func (s *stubAuthService) GetMe(ctx context.Context, userID uuid.UUID) (dto.UserResponse, error) {
	if s.getMeFn == nil {
		return dto.UserResponse{}, errors.New("unexpected GetMe call")
	}
	return s.getMeFn(ctx, userID)
}

func (s *stubAuthService) UpdateMe(ctx context.Context, userID uuid.UUID, req dto.UpdateMeRequest, ipAddress string) (dto.UserResponse, error) {
	if s.updateMeFn == nil {
		return dto.UserResponse{}, errors.New("unexpected UpdateMe call")
	}
	return s.updateMeFn(ctx, userID, req, ipAddress)
}

func findCookie(resp *http.Response, name string) *http.Cookie {
	for _, ck := range resp.Cookies() {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func decodeErrorEnvelope(t *testing.T, body []byte) dto.ErrorResponse {
	t.Helper()
	var env dto.ErrorResponse
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode error envelope %q: %v", string(body), err)
	}
	return env
}

func TestNormalizeOriginValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		input  string
		want   string
		wantOK bool
	}{
		{name: "standard http origin", input: "http://localhost:4200", want: "http://localhost:4200", wantOK: true},
		{name: "standard https origin", input: "https://app.crowdline.et", want: "https://app.crowdline.et", wantOK: true},
		{name: "hostname casing normalized", input: "HTTPS://App.Crowdline.ET", want: "https://app.crowdline.et", wantOK: true},
		{name: "trailing slash normalized", input: "https://app.crowdline.et/", want: "https://app.crowdline.et", wantOK: true},
		{name: "explicit default http port 80 stripped", input: "http://localhost:80", want: "http://localhost", wantOK: true},
		{name: "explicit default https port 443 stripped", input: "https://app.crowdline.et:443/", want: "https://app.crowdline.et", wantOK: true},
		{name: "leading zero default port 080 normalized", input: "http://localhost:080", want: "http://localhost", wantOK: true},
		{name: "non-default http port preserved", input: "http://localhost:4201", want: "http://localhost:4201", wantOK: true},
		{name: "non-default https port 8443 preserved", input: "https://app.crowdline.et:8443", want: "https://app.crowdline.et:8443", wantOK: true},
		{name: "port 443 on http is non-default and preserved", input: "http://app.crowdline.et:443", want: "http://app.crowdline.et:443", wantOK: true},
		{name: "port 80 on https is non-default and preserved", input: "https://app.crowdline.et:80", want: "https://app.crowdline.et:80", wantOK: true},
		{name: "ipv6 non-default port", input: "http://[::1]:4200", want: "http://[::1]:4200", wantOK: true},
		{name: "ipv6 default https port stripped", input: "https://[::1]:443", want: "https://[::1]", wantOK: true},
		{name: "empty string rejected", input: "   ", wantOK: false},
		{name: "wildcard rejected", input: "*", wantOK: false},
		{name: "null origin rejected", input: "null", wantOK: false},
		{name: "invalid scheme ftp rejected", input: "ftp://app.crowdline.et", wantOK: false},
		{name: "invalid scheme javascript rejected", input: "javascript:alert(1)", wantOK: false},
		{name: "missing host rejected", input: "https://", wantOK: false},
		{name: "path other than root rejected", input: "https://app.crowdline.et/api", wantOK: false},
		{name: "query string rejected", input: "https://app.crowdline.et?foo=bar", wantOK: false},
		{name: "bare question mark rejected", input: "https://app.crowdline.et?", wantOK: false},
		{name: "fragment rejected", input: "https://app.crowdline.et#section", wantOK: false},
		{name: "bare hash rejected", input: "https://app.crowdline.et#", wantOK: false},
		{name: "userinfo rejected", input: "https://user:pass@app.crowdline.et", wantOK: false},
		{name: "empty userinfo rejected", input: "https://@app.crowdline.et", wantOK: false},
		{name: "trailing colon rejected", input: "https://app.crowdline.et:", wantOK: false},
		{name: "non-numeric port rejected", input: "https://app.crowdline.et:abc", wantOK: false},
		{name: "out of range port rejected", input: "https://app.crowdline.et:70000", wantOK: false},
		{name: "zero port rejected", input: "https://app.crowdline.et:0", wantOK: false},
		{name: "malformed URL rejected", input: "://bad", wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := utils.NormalizeOrigin(tc.input)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("utils.NormalizeOrigin(%q) = (%q, %v); want (%q, %v)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestAuthHandlerRegister(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("success creates user and returns 201", func(t *testing.T) {
		t.Parallel()
		expectedID := uuid.New()
		var gotReq dto.RegisterRequest
		var gotIP string

		h := NewAuthHandler(&stubAuthService{
			registerFn: func(_ context.Context, req dto.RegisterRequest, ip string) (dto.UserResponse, error) {
				gotReq = req
				gotIP = ip
				return dto.UserResponse{
					ID:       expectedID,
					FullName: req.FullName,
					Email:    strings.ToLower(req.Email),
					Role:     req.Role,
					IsActive: true,
				}, nil
			},
		}, false, 7*24*time.Hour, []string{"http://localhost:4200"})

		r := gin.New()
		r.POST("/api/v1/auth/register", h.Register)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{
			"full_name":"Abebe Bikila",
			"email":"Abebe@Example.com",
			"password":"StrongPassword123!",
			"role":"CUSTOMER"
		}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.10:5555"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201 Created, got %d (%s)", w.Code, w.Body.String())
		}
		if gotReq.Email != "Abebe@Example.com" || gotReq.Role != models.RoleCustomer || gotIP != "198.51.100.10" {
			t.Fatalf("unexpected service arguments: req=%+v ip=%q", gotReq, gotIP)
		}
	})

	t.Run("validation failure returns 400 without calling service", func(t *testing.T) {
		t.Parallel()
		called := false
		h := NewAuthHandler(&stubAuthService{
			registerFn: func(_ context.Context, _ dto.RegisterRequest, _ string) (dto.UserResponse, error) {
				called = true
				return dto.UserResponse{}, nil
			},
		}, false, 7*24*time.Hour, nil)

		r := gin.New()
		r.POST("/api/v1/auth/register", h.Register)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"invalid"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", w.Code)
		}
		if called {
			t.Fatal("service must not be called on DTO binding failure")
		}
	})
}

func TestAuthHandlerLogin(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("success sets HttpOnly SameSite=Lax Secure cookie and excludes raw refresh token from JSON", func(t *testing.T) {
		t.Parallel()
		userID := uuid.New()
		const rawRefresh = "opaque-refresh-token-value"
		const ttl = 7 * 24 * time.Hour

		h := NewAuthHandler(&stubAuthService{
			loginFn: func(_ context.Context, req dto.LoginRequest, _ string) (dto.AuthSessionResult, error) {
				return dto.AuthSessionResult{
					Response: dto.LoginResponse{
						AccessToken: "jwt-access-token",
						User: dto.UserResponse{
							ID:       userID,
							Email:    req.Email,
							Role:     models.RoleCustomer,
							IsActive: true,
						},
					},
					RawRefreshToken: rawRefresh,
				}, nil
			},
		}, true, ttl, []string{"https://app.crowdline.et"})

		r := gin.New()
		r.POST("/api/v1/auth/login", h.Login)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
			"email":"customer@crowdline.et",
			"password":"StrongPassword123!"
		}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d (%s)", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), rawRefresh) {
			t.Fatal("raw refresh token must never appear in JSON response body")
		}

		ck := findCookie(w.Result(), RefreshCookieName)
		if ck == nil {
			t.Fatal("expected refresh_token Set-Cookie header")
		}
		if ck.Value != rawRefresh || ck.Path != RefreshCookiePath || !ck.HttpOnly || !ck.Secure ||
			ck.SameSite != http.SameSiteLaxMode || ck.MaxAge != int(ttl.Seconds()) {
			t.Fatalf("unexpected cookie attributes: %+v", ck)
		}
	})

	t.Run("invalid credentials returns 401 without setting cookie", func(t *testing.T) {
		t.Parallel()
		h := NewAuthHandler(&stubAuthService{
			loginFn: func(_ context.Context, _ dto.LoginRequest, _ string) (dto.AuthSessionResult, error) {
				return dto.AuthSessionResult{}, domain.NewError(domain.ErrUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password", nil)
			},
		}, true, 7*24*time.Hour, nil)

		r := gin.New()
		r.POST("/api/v1/auth/login", h.Login)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
			"email":"customer@crowdline.et",
			"password":"WrongPassword!"
		}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", w.Code)
		}
		if ck := findCookie(w.Result(), RefreshCookieName); ck != nil {
			t.Fatalf("expected no refresh_token cookie on failed login, got %+v", ck)
		}
	})
}

func TestAuthHandlerRefresh(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	allowedOrigins := []string{"http://localhost:4200"}

	t.Run("success rotates refresh cookie", func(t *testing.T) {
		t.Parallel()
		var gotToken, gotIP string
		h := NewAuthHandler(&stubAuthService{
			refreshFn: func(_ context.Context, rawToken, ip string) (dto.RefreshSessionResult, error) {
				gotToken = rawToken
				gotIP = ip
				return dto.RefreshSessionResult{
					Response:        dto.RefreshResponse{AccessToken: "new-jwt"},
					RawRefreshToken: "rotated-refresh-token",
				}, nil
			},
		}, false, 7*24*time.Hour, allowedOrigins)

		r := gin.New()
		r.POST("/api/v1/auth/refresh", h.Refresh)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
		req.Header.Set("Origin", "http://localhost:4200")
		req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "old-refresh-token"})
		req.RemoteAddr = "203.0.113.5:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d (%s)", w.Code, w.Body.String())
		}
		if gotToken != "old-refresh-token" || gotIP != "203.0.113.5" {
			t.Fatalf("unexpected service arguments: token=%q ip=%q", gotToken, gotIP)
		}
		if strings.Contains(w.Body.String(), "rotated-refresh-token") {
			t.Fatal("raw rotated refresh token must not appear in JSON body")
		}
		ck := findCookie(w.Result(), RefreshCookieName)
		if ck == nil || ck.Value != "rotated-refresh-token" || !ck.HttpOnly || ck.MaxAge <= 0 {
			t.Fatalf("expected rotated refresh cookie, got %+v", ck)
		}
	})

	t.Run("missing cookie returns 401 and clears cookie", func(t *testing.T) {
		t.Parallel()
		called := false
		h := NewAuthHandler(&stubAuthService{
			refreshFn: func(_ context.Context, _, _ string) (dto.RefreshSessionResult, error) {
				called = true
				return dto.RefreshSessionResult{}, nil
			},
		}, false, 7*24*time.Hour, allowedOrigins)

		r := gin.New()
		r.POST("/api/v1/auth/refresh", h.Refresh)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
		req.Header.Set("Origin", "http://localhost:4200")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized || called {
			t.Fatalf("expected 401 without service call, got code=%d called=%v", w.Code, called)
		}
		ck := findCookie(w.Result(), RefreshCookieName)
		if ck == nil || ck.Value != "" || ck.MaxAge > 0 {
			t.Fatalf("expected cleared cookie, got %+v", ck)
		}
	})

	clearCookieCases := []struct {
		name       string
		serviceErr error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid refresh token clears cookie",
			serviceErr: domain.NewError(domain.ErrUnauthorized, "INVALID_REFRESH_TOKEN", "Refresh token is invalid", nil),
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_REFRESH_TOKEN",
		},
		{
			name:       "expired or revoked refresh token clears cookie",
			serviceErr: domain.NewError(domain.ErrUnauthorized, "REFRESH_TOKEN_EXPIRED_OR_REVOKED", "Refresh token has expired or been revoked", nil),
			wantStatus: http.StatusUnauthorized,
			wantCode:   "REFRESH_TOKEN_EXPIRED_OR_REVOKED",
		},
		{
			name:       "refresh token reuse clears cookie",
			serviceErr: domain.NewError(domain.ErrUnauthorized, "REFRESH_TOKEN_REUSE_DETECTED", "Refresh token reuse detected; session revoked", nil),
			wantStatus: http.StatusUnauthorized,
			wantCode:   "REFRESH_TOKEN_REUSE_DETECTED",
		},
		{
			name:       "deactivated user clears cookie",
			serviceErr: domain.NewError(domain.ErrForbidden, "ACCOUNT_DEACTIVATED", "Your account has been deactivated", nil),
			wantStatus: http.StatusForbidden,
			wantCode:   "ACCOUNT_DEACTIVATED",
		},
	}

	for _, tc := range clearCookieCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := NewAuthHandler(&stubAuthService{
				refreshFn: func(_ context.Context, _, _ string) (dto.RefreshSessionResult, error) {
					return dto.RefreshSessionResult{}, tc.serviceErr
				},
			}, true, 7*24*time.Hour, allowedOrigins)

			r := gin.New()
			r.POST("/api/v1/auth/refresh", h.Refresh)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
			req.Header.Set("Origin", "http://localhost:4200")
			req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "some-token"})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (%s)", tc.wantStatus, w.Code, w.Body.String())
			}
			env := decodeErrorEnvelope(t, w.Body.Bytes())
			if env.Error.Code != tc.wantCode {
				t.Fatalf("expected error code %q, got %q", tc.wantCode, env.Error.Code)
			}
			ck := findCookie(w.Result(), RefreshCookieName)
			if ck == nil || ck.Value != "" || ck.MaxAge > 0 || ck.Path != RefreshCookiePath || !ck.HttpOnly || !ck.Secure {
				t.Fatalf("expected cleared refresh cookie, got %+v", ck)
			}
		})
	}

	preserveCookieCases := []struct {
		name       string
		serviceErr error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "transient database outage preserves cookie",
			serviceErr: errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_ERROR",
		},
		{
			name:       "context deadline exceeded preserves cookie",
			serviceErr: context.DeadlineExceeded,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_ERROR",
		},
		{
			name:       "unexpected internal error preserves cookie",
			serviceErr: errors.New("unexpected signing subsystem failure"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_ERROR",
		},
		{
			name:       "non-session conflict error preserves cookie",
			serviceErr: domain.ErrConflict,
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
	}

	for _, tc := range preserveCookieCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := NewAuthHandler(&stubAuthService{
				refreshFn: func(_ context.Context, _, _ string) (dto.RefreshSessionResult, error) {
					return dto.RefreshSessionResult{}, tc.serviceErr
				},
			}, true, 7*24*time.Hour, allowedOrigins)

			r := gin.New()
			r.POST("/api/v1/auth/refresh", h.Refresh)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
			req.Header.Set("Origin", "http://localhost:4200")
			req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "valid-session-token"})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (%s)", tc.wantStatus, w.Code, w.Body.String())
			}
			env := decodeErrorEnvelope(t, w.Body.Bytes())
			if env.Error.Code != tc.wantCode {
				t.Fatalf("expected error code %q, got %q", tc.wantCode, env.Error.Code)
			}
			if ck := findCookie(w.Result(), RefreshCookieName); ck != nil {
				t.Fatalf("expected existing cookie to be preserved (no Set-Cookie header), got %+v", ck)
			}
		})
	}
}

func TestAuthHandlerLogout(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	allowedOrigins := []string{"http://localhost:4200"}

	t.Run("authenticated logout passes actor userID and cookie and clears cookie", func(t *testing.T) {
		t.Parallel()
		actorID := uuid.New()
		var gotCookie, gotIP string
		var gotActor *uuid.UUID

		h := NewAuthHandler(&stubAuthService{
			logoutFn: func(_ context.Context, rawToken string, actor *uuid.UUID, ip string) error {
				gotCookie = rawToken
				gotActor = actor
				gotIP = ip
				return nil
			},
		}, false, 7*24*time.Hour, allowedOrigins)

		r := gin.New()
		r.POST("/api/v1/auth/logout", func(c *gin.Context) {
			c.Set(middleware.ContextKeyUserID, actorID)
			h.Logout(c)
		})

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		req.Header.Set("Origin", "http://localhost:4200")
		req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "session-cookie"})
		req.RemoteAddr = "192.0.2.44:9999"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNoContent {
			t.Fatalf("expected 204 No Content, got %d (%s)", w.Code, w.Body.String())
		}
		if gotCookie != "session-cookie" || gotActor == nil || *gotActor != actorID || gotIP != "192.0.2.44" {
			t.Fatalf("unexpected logout arguments: cookie=%q actor=%v ip=%q", gotCookie, gotActor, gotIP)
		}
		ck := findCookie(w.Result(), RefreshCookieName)
		if ck == nil || ck.Value != "" || ck.MaxAge > 0 {
			t.Fatalf("expected cleared refresh cookie, got %+v", ck)
		}
	})

	t.Run("unauthenticated logout (missing/expired access token) revokes cookie with nil actor", func(t *testing.T) {
		t.Parallel()
		var gotCookie string
		actorWasNil := false

		h := NewAuthHandler(&stubAuthService{
			logoutFn: func(_ context.Context, rawToken string, actor *uuid.UUID, _ string) error {
				gotCookie = rawToken
				actorWasNil = actor == nil
				return nil
			},
		}, false, 7*24*time.Hour, allowedOrigins)

		r := gin.New()
		r.POST("/api/v1/auth/logout", h.Logout)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		req.Header.Set("Origin", "http://localhost:4200")
		req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "cookie-only-token"})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNoContent {
			t.Fatalf("expected 204 No Content, got %d", w.Code)
		}
		if gotCookie != "cookie-only-token" || !actorWasNil {
			t.Fatalf("expected cookie-only logout with nil actor, got cookie=%q actorWasNil=%v", gotCookie, actorWasNil)
		}
		ck := findCookie(w.Result(), RefreshCookieName)
		if ck == nil || ck.Value != "" || ck.MaxAge > 0 {
			t.Fatalf("expected cleared cookie, got %+v", ck)
		}
	})

	t.Run("logout clears cookie even when service returns an error", func(t *testing.T) {
		t.Parallel()
		h := NewAuthHandler(&stubAuthService{
			logoutFn: func(_ context.Context, _ string, _ *uuid.UUID, _ string) error {
				return domain.ErrUnauthorized
			},
		}, false, 7*24*time.Hour, allowedOrigins)

		r := gin.New()
		r.POST("/api/v1/auth/logout", h.Logout)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		req.Header.Set("Origin", "http://localhost:4200")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", w.Code)
		}
		ck := findCookie(w.Result(), RefreshCookieName)
		if ck == nil || ck.Value != "" || ck.MaxAge > 0 {
			t.Fatalf("expected cookie cleared even on logout service error, got %+v", ck)
		}
	})
}

func TestAuthHandlerCSRFOriginValidation(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	allowedOrigins := []string{
		"HTTP://Localhost:4200/",
		"https://app.crowdline.et:443",
	}

	cases := []struct {
		name         string
		origin       string
		referer      string
		wantAllowed  bool
		wantEndpoint string
	}{
		{name: "allowed Origin matches normalized allowlist", origin: "http://localhost:4200", wantAllowed: true},
		{name: "allowed https Origin with explicit default port 443", origin: "https://APP.CROWDLINE.ET:443", wantAllowed: true},
		{name: "disallowed Origin host rejected", origin: "https://evil.example.com", wantAllowed: false},
		{name: "disallowed Origin different port rejected", origin: "http://localhost:4201", wantAllowed: false},
		{name: "missing Origin and Referer rejected", wantAllowed: false},
		{name: "allowed Referer used when Origin is absent", referer: "https://app.crowdline.et/events/123?tab=tickets", wantAllowed: true},
		{name: "disallowed Referer rejected when Origin is absent", referer: "https://evil.example.com/phish", wantAllowed: false},
		{name: "malformed Referer rejected when Origin is absent", referer: "not-a-valid-url", wantAllowed: false},
		{name: "invalid Origin does NOT fall back to allowed Referer", origin: "https://evil.example.com", referer: "http://localhost:4200/auth/refresh", wantAllowed: false},
		{name: "malformed Origin does NOT fall back to allowed Referer", origin: "http://localhost:4200/subpath", referer: "http://localhost:4200/auth/refresh", wantAllowed: false},
	}

	for _, endpoint := range []string{"refresh", "logout"} {
		ep := endpoint
		for _, tc := range cases {
			c := tc
			t.Run(ep+"_"+c.name, func(t *testing.T) {
				t.Parallel()

				serviceCalled := false
				h := NewAuthHandler(&stubAuthService{
					refreshFn: func(_ context.Context, _, _ string) (dto.RefreshSessionResult, error) {
						serviceCalled = true
						return dto.RefreshSessionResult{
							Response:        dto.RefreshResponse{AccessToken: "jwt"},
							RawRefreshToken: "new-token",
						}, nil
					},
					logoutFn: func(_ context.Context, _ string, _ *uuid.UUID, _ string) error {
						serviceCalled = true
						return nil
					},
				}, false, 7*24*time.Hour, allowedOrigins)

				r := gin.New()
				r.POST("/api/v1/auth/refresh", h.Refresh)
				r.POST("/api/v1/auth/logout", h.Logout)

				req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/"+ep, nil)
				req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "existing-cookie"})
				if c.origin != "" {
					req.Header.Set("Origin", c.origin)
				}
				if c.referer != "" {
					req.Header.Set("Referer", c.referer)
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)

				if c.wantAllowed {
					if !serviceCalled || (w.Code != http.StatusOK && w.Code != http.StatusNoContent) {
						t.Fatalf("expected allowed request to invoke service, got code=%d called=%v (%s)", w.Code, serviceCalled, w.Body.String())
					}
					return
				}

				if w.Code != http.StatusForbidden {
					t.Fatalf("expected 403 Forbidden, got %d (%s)", w.Code, w.Body.String())
				}
				env := decodeErrorEnvelope(t, w.Body.Bytes())
				if env.Error.Code != "CSRF_ORIGIN_FORBIDDEN" {
					t.Fatalf("expected CSRF_ORIGIN_FORBIDDEN, got %q", env.Error.Code)
				}
				if serviceCalled {
					t.Fatal("service must not be invoked when CSRF origin validation fails")
				}
				if ck := findCookie(w.Result(), RefreshCookieName); ck != nil {
					t.Fatalf("CSRF rejection must not modify or clear cookies, got %+v", ck)
				}
			})
		}
	}
}

func TestAuthHandlerGetMeAndUpdateMe(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("GetMe unauthenticated returns 401 without calling service", func(t *testing.T) {
		t.Parallel()
		called := false
		h := NewAuthHandler(&stubAuthService{
			getMeFn: func(_ context.Context, _ uuid.UUID) (dto.UserResponse, error) {
				called = true
				return dto.UserResponse{}, nil
			},
		}, false, 7*24*time.Hour, nil)

		r := gin.New()
		r.GET("/api/v1/auth/me", h.GetMe)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized || called {
			t.Fatalf("expected 401 without service call, got code=%d called=%v", w.Code, called)
		}
	})

	t.Run("GetMe authenticated returns 200 and passes exact userID", func(t *testing.T) {
		t.Parallel()
		userID := uuid.New()
		var gotID uuid.UUID
		h := NewAuthHandler(&stubAuthService{
			getMeFn: func(_ context.Context, id uuid.UUID) (dto.UserResponse, error) {
				gotID = id
				return dto.UserResponse{ID: id, Email: "me@crowdline.et", Role: models.RoleCustomer, IsActive: true}, nil
			},
		}, false, 7*24*time.Hour, nil)

		r := gin.New()
		r.GET("/api/v1/auth/me", func(c *gin.Context) {
			c.Set(middleware.ContextKeyUserID, userID)
			h.GetMe(c)
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK || gotID != userID {
			t.Fatalf("expected 200 OK for user %s, got code=%d gotID=%s", userID, w.Code, gotID)
		}
	})

	t.Run("UpdateMe success and validation failure", func(t *testing.T) {
		t.Parallel()
		userID := uuid.New()
		var gotID uuid.UUID
		var gotReq dto.UpdateMeRequest
		var gotIP string

		h := NewAuthHandler(&stubAuthService{
			updateMeFn: func(_ context.Context, id uuid.UUID, req dto.UpdateMeRequest, ip string) (dto.UserResponse, error) {
				gotID = id
				gotReq = req
				gotIP = ip
				return dto.UserResponse{ID: id, FullName: *req.FullName, Role: models.RoleCustomer, IsActive: true}, nil
			},
		}, false, 7*24*time.Hour, nil)

		r := gin.New()
		r.PATCH("/api/v1/auth/me", func(c *gin.Context) {
			c.Set(middleware.ContextKeyUserID, userID)
			h.UpdateMe(c)
		})

		// Invalid short full_name fails DTO validation before reaching service
		badReq := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", strings.NewReader(`{"full_name":"A"}`))
		badReq.Header.Set("Content-Type", "application/json")
		badW := httptest.NewRecorder()
		r.ServeHTTP(badW, badReq)
		if badW.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request, got %d", badW.Code)
		}

		// Valid update passes exact arguments
		goodReq := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", bytes.NewBufferString(`{"full_name":"Updated Name"}`))
		goodReq.Header.Set("Content-Type", "application/json")
		goodReq.RemoteAddr = "198.51.100.88:4000"
		goodW := httptest.NewRecorder()
		r.ServeHTTP(goodW, goodReq)

		if goodW.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d (%s)", goodW.Code, goodW.Body.String())
		}
		if gotID != userID || gotReq.FullName == nil || *gotReq.FullName != "Updated Name" || gotIP != "198.51.100.88" {
			t.Fatalf("unexpected UpdateMe service args: id=%s req=%+v ip=%q", gotID, gotReq, gotIP)
		}
	})
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/handlers"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/utils"
)

func validateSafeTestDSN(rawDSN string) (string, error) {
	if strings.TrimSpace(rawDSN) == "" {
		return "", errors.New("TEST_DATABASE_URL is empty")
	}

	parsedURL, err := url.Parse(rawDSN)
	if err != nil {
		return "", fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}

	if parsedURL.Scheme != "postgres" && parsedURL.Scheme != "postgresql" {
		return "", fmt.Errorf("TEST_DATABASE_URL scheme must be postgres or postgresql, got %q", parsedURL.Scheme)
	}

	if parsedURL.Hostname() != "127.0.0.1" {
		return "", fmt.Errorf("TEST_DATABASE_URL host must be 127.0.0.1, got %q", parsedURL.Hostname())
	}

	if parsedURL.Port() != "15432" {
		return "", fmt.Errorf("TEST_DATABASE_URL port must be 15432, got %q", parsedURL.Port())
	}

	dbName := strings.TrimPrefix(parsedURL.Path, "/")
	if dbName != "crowdline_isolated_test" {
		return "", fmt.Errorf("TEST_DATABASE_URL database must be crowdline_isolated_test, got %q", dbName)
	}

	return parsedURL.String(), nil
}

func setupAPIIntegrationDB(t *testing.T) *gorm.DB {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping full API PostgreSQL integration test")
	}

	safeDSN, err := validateSafeTestDSN(databaseURL)
	if err != nil {
		t.Fatalf("unsafe TEST_DATABASE_URL rejected: %v", err)
	}

	db, err := database.Connect(
		context.Background(),
		safeDSN,
		database.PoolConfig{
			MaxOpenConns:           5,
			MaxIdleConns:           2,
			ConnMaxLifetimeMinutes: 30,
			ConnMaxIdleTimeMinutes: 5,
		},
	)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQL handle: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	cleanupSQL := []string{
		"DELETE FROM tickets",
		"DELETE FROM commission_records",
		"DELETE FROM commission_rules",
		"DELETE FROM payments",
		"DELETE FROM order_items",
		"DELETE FROM orders",
		"DELETE FROM reservation_items",
		"DELETE FROM reservations",
		"DELETE FROM ticket_categories",
		"DELETE FROM event_images",
		"DELETE FROM event_documents",
		"DELETE FROM events",
		"DELETE FROM organizer_documents",
		"DELETE FROM organizer_profiles",
		"DELETE FROM notifications",
		"DELETE FROM refresh_tokens",
		"DELETE FROM users WHERE id NOT IN (SELECT user_id FROM audit_logs WHERE user_id IS NOT NULL)",
	}
	for _, stmt := range cleanupSQL {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("clean (%s): %v", stmt, err)
		}
	}

	return db
}

func TestAuthHTTPCookieCSRFAndRateLimit(t *testing.T) {
	router, err := newRouterWithOptions(RouterOptions{
		UploadDir:             t.TempDir(),
		DB:                    nil,
		EnableSwagger:         false,
		CookieSecure:          true,
		JWTSecret:             "0123456789abcdef0123456789abcdef",
		AccessTokenTTLMinutes: 15,
		RefreshTokenTTLDays:   7,
		CORSAllowedOrigins:    []string{"http://localhost:4200"},
		AuthRateLimitPerMin:   3,
	})
	if err != nil {
		t.Fatalf("newRouterWithOptions: %v", err)
	}

	// 1. Refresh without Origin/Referer is blocked by CSRF guard with 403
	reqNoOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqNoOrigin.RemoteAddr = "198.51.100.10:1234"
	recNoOrigin := httptest.NewRecorder()
	router.ServeHTTP(recNoOrigin, reqNoOrigin)
	if recNoOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when Origin/Referer missing on refresh, got %d", recNoOrigin.Code)
	}

	// 2. Refresh from disallowed Origin is blocked with 403
	reqEvilOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqEvilOrigin.RemoteAddr = "198.51.100.11:1234"
	reqEvilOrigin.Header.Set("Origin", "https://evil.example.com")
	recEvilOrigin := httptest.NewRecorder()
	router.ServeHTTP(recEvilOrigin, reqEvilOrigin)
	if recEvilOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted Origin on refresh, got %d", recEvilOrigin.Code)
	}

	// 3. Refresh from allowed Origin without cookie returns 401 and clears HttpOnly cookie
	reqMissingCookie := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqMissingCookie.RemoteAddr = "198.51.100.12:1234"
	reqMissingCookie.Header.Set("Origin", "http://localhost:4200")
	recMissingCookie := httptest.NewRecorder()
	router.ServeHTTP(recMissingCookie, reqMissingCookie)
	if recMissingCookie.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing refresh cookie, got %d", recMissingCookie.Code)
	}
	var clearedCookie *http.Cookie
	for _, c := range recMissingCookie.Result().Cookies() {
		if c.Name == handlers.RefreshCookieName {
			clearedCookie = c
			break
		}
	}
	if clearedCookie == nil || clearedCookie.MaxAge >= 0 || !clearedCookie.HttpOnly || !clearedCookie.Secure {
		t.Fatalf("expected cleared Secure HttpOnly refresh_token cookie, got %+v", clearedCookie)
	}

	// 4. Per-IP rate limiter triggers 429 on 4th request from same IP
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString("{invalid-json"))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.50:9000"
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("attempt %d expected 400 validation error, got %d", i+1, rec.Code)
		}
	}

	reqLimited := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString("{invalid-json"))
	reqLimited.Header.Set("Content-Type", "application/json")
	reqLimited.RemoteAddr = "198.51.100.50:9000"
	recLimited := httptest.NewRecorder()
	router.ServeHTTP(recLimited, reqLimited)
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("4th attempt expected 429 RATE_LIMIT_EXCEEDED, got %d", recLimited.Code)
	}
	if recLimited.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
}

func TestAuthAndAdminUsersEndToEndIntegration(t *testing.T) {
	db := setupAPIIntegrationDB(t)

	router, err := newRouterWithOptions(RouterOptions{
		UploadDir:             t.TempDir(),
		DB:                    db,
		EnableSwagger:         false,
		CookieSecure:          false,
		JWTSecret:             "0123456789abcdef0123456789abcdef",
		AccessTokenTTLMinutes: 15,
		RefreshTokenTTLDays:   7,
		CORSAllowedOrigins:    []string{"http://localhost:4200"},
		AuthRateLimitPerMin:   100,
	})
	if err != nil {
		t.Fatalf("newRouterWithOptions: %v", err)
	}

	doJSON := func(method, path string, body any, bearer string, cookies []*http.Cookie, origin string) *httptest.ResponseRecorder {
		var reqBody *bytes.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			reqBody = bytes.NewReader(raw)
		} else {
			reqBody = bytes.NewReader(nil)
		}

		req := httptest.NewRequest(method, path, reqBody)
		req.RemoteAddr = "127.0.0.1:43210"
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	runSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	custEmail := "birtukan-" + runSuffix + "@crowdline.et"
	adminEmail := "admin-" + runSuffix + "@crowdline.et"

	// 1. Register CUSTOMER succeeds (201) and excludes password_hash
	regCust := doJSON(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"full_name": "Birtukan Bekele",
		"email":     custEmail,
		"password":  "SecurePass123!",
		"phone":     "+251911234567",
		"role":      "CUSTOMER",
	}, "", nil, "")
	if regCust.Code != http.StatusCreated {
		t.Fatalf("register customer expected 201, got %d: %s", regCust.Code, regCust.Body.String())
	}
	if strings.Contains(regCust.Body.String(), "password_hash") {
		t.Fatal("register response leaked password_hash")
	}

	// 2. Register ADMIN is rejected (403)
	regAdmin := doJSON(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"full_name": "Fake Admin",
		"email":     "fake-admin-" + runSuffix + "@crowdline.et",
		"password":  "SecurePass123!",
		"role":      "ADMIN",
	}, "", nil, "")
	if regAdmin.Code != http.StatusForbidden {
		t.Fatalf("register ADMIN expected 403, got %d", regAdmin.Code)
	}

	// 3. Duplicate email is rejected (409)
	regDup := doJSON(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"full_name": "Duplicate User",
		"email":     strings.ToUpper(custEmail),
		"password":  "SecurePass123!",
		"role":      "ORGANIZER",
	}, "", nil, "")
	if regDup.Code != http.StatusConflict {
		t.Fatalf("duplicate email expected 409, got %d", regDup.Code)
	}

	// 4. Login issues access_token and HttpOnly SameSite=Lax refresh_token cookie
	loginRec := doJSON(http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    custEmail,
		"password": "SecurePass123!",
	}, "", nil, "")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login expected 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}

	var loginEnv struct {
		Data dto.LoginResponse `json:"data"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginEnv); err != nil {
		t.Fatalf("unmarshal login response: %v", err)
	}
	if loginEnv.Data.AccessToken == "" {
		t.Fatal("expected non-empty access_token in login response")
	}

	var cookie1 *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == handlers.RefreshCookieName {
			cookie1 = c
			break
		}
	}
	if cookie1 == nil || cookie1.Value == "" || !cookie1.HttpOnly || cookie1.SameSite != http.SameSiteLaxMode || cookie1.Path != handlers.RefreshCookiePath {
		t.Fatalf("unexpected refresh_token cookie attributes: %+v", cookie1)
	}

	// 5. GET /api/v1/auth/me and PATCH /api/v1/auth/me succeed with Bearer access_token
	meRec := doJSON(http.MethodGet, "/api/v1/auth/me", nil, loginEnv.Data.AccessToken, nil, "")
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/me expected 200, got %d: %s", meRec.Code, meRec.Body.String())
	}
	patchMeRec := doJSON(http.MethodPatch, "/api/v1/auth/me", map[string]any{
		"full_name": "Birtukan Updated",
	}, loginEnv.Data.AccessToken, nil, "")
	if patchMeRec.Code != http.StatusOK {
		t.Fatalf("PATCH /auth/me expected 200, got %d: %s", patchMeRec.Code, patchMeRec.Body.String())
	}

	// 6. Refresh rotates cookie1 -> cookie2 and returns new access_token
	refreshRec := doJSON(http.MethodPost, "/api/v1/auth/refresh", nil, "", []*http.Cookie{cookie1}, "http://localhost:4200")
	if refreshRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/refresh expected 200, got %d: %s", refreshRec.Code, refreshRec.Body.String())
	}
	var refreshEnv struct {
		Data dto.RefreshResponse `json:"data"`
	}
	if err := json.Unmarshal(refreshRec.Body.Bytes(), &refreshEnv); err != nil {
		t.Fatalf("unmarshal refresh response: %v", err)
	}
	var cookie2 *http.Cookie
	for _, c := range refreshRec.Result().Cookies() {
		if c.Name == handlers.RefreshCookieName {
			cookie2 = c
			break
		}
	}
	if cookie2 == nil || cookie2.Value == "" || cookie2.Value == cookie1.Value {
		t.Fatalf("expected rotated refresh cookie distinct from cookie1, got %+v", cookie2)
	}

	// 7. Replaying rotated cookie1 triggers reuse detection (401), clears cookie, and revokes cookie2
	replayRec := doJSON(http.MethodPost, "/api/v1/auth/refresh", nil, "", []*http.Cookie{cookie1}, "http://localhost:4200")
	if replayRec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed refresh cookie expected 401, got %d", replayRec.Code)
	}
	afterReplayRec := doJSON(http.MethodPost, "/api/v1/auth/refresh", nil, "", []*http.Cookie{cookie2}, "http://localhost:4200")
	if afterReplayRec.Code != http.StatusUnauthorized {
		t.Fatalf("child cookie2 after family revocation expected 401, got %d", afterReplayRec.Code)
	}

	// 8. Seed an ADMIN directly in PostgreSQL and test admin RBAC + immediate deactivation
	adminHash, err := utils.HashPassword("AdminSecretPass123!")
	if err != nil {
		t.Fatalf("hash admin password: %v", err)
	}
	adminUser := &models.User{
		ID:           uuid.New(),
		FullName:     "Platform Admin",
		Email:        adminEmail,
		PasswordHash: adminHash,
		Role:         models.RoleAdmin,
		IsActive:     true,
		TokenVersion: 1,
	}
	if err := db.Create(adminUser).Error; err != nil {
		t.Fatalf("insert admin user: %v", err)
	}

	// Customer cannot access /api/v1/admin/users (403)
	forbiddenAdminList := doJSON(http.MethodGet, "/api/v1/admin/users", nil, refreshEnv.Data.AccessToken, nil, "")
	if forbiddenAdminList.Code != http.StatusForbidden {
		t.Fatalf("customer accessing /admin/users expected 403, got %d", forbiddenAdminList.Code)
	}

	// Login as ADMIN
	adminLoginRec := doJSON(http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    adminEmail,
		"password": "AdminSecretPass123!",
	}, "", nil, "")
	if adminLoginRec.Code != http.StatusOK {
		t.Fatalf("admin login expected 200, got %d", adminLoginRec.Code)
	}
	var adminLoginEnv struct {
		Data dto.LoginResponse `json:"data"`
	}
	if err := json.Unmarshal(adminLoginRec.Body.Bytes(), &adminLoginEnv); err != nil {
		t.Fatalf("unmarshal admin login: %v", err)
	}

	// Admin lists users filtered by current test run email (200 with pagination)
	adminListRec := doJSON(http.MethodGet, "/api/v1/admin/users?q="+url.QueryEscape(custEmail)+"&page=1&limit=10", nil, adminLoginEnv.Data.AccessToken, nil, "")
	if adminListRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/users expected 200, got %d: %s", adminListRec.Code, adminListRec.Body.String())
	}

	// Logout clears cookie and revokes the admin refresh session
	var adminCookie *http.Cookie
	for _, c := range adminLoginRec.Result().Cookies() {
		if c.Name == handlers.RefreshCookieName {
			adminCookie = c
			break
		}
	}
	logoutRec := doJSON(http.MethodPost, "/api/v1/auth/logout", nil, adminLoginEnv.Data.AccessToken, []*http.Cookie{adminCookie}, "http://localhost:4200")
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("POST /auth/logout expected 204, got %d: %s", logoutRec.Code, logoutRec.Body.String())
	}
	postLogoutRefresh := doJSON(http.MethodPost, "/api/v1/auth/refresh", nil, "", []*http.Cookie{adminCookie}, "http://localhost:4200")
	if postLogoutRefresh.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout expected 401, got %d", postLogoutRefresh.Code)
	}

	// Admin cannot deactivate self (403)
	selfDeactRec := doJSON(
		http.MethodPatch,
		"/api/v1/admin/users/"+adminUser.ID.String()+"/status",
		map[string]any{"is_active": false},
		adminLoginEnv.Data.AccessToken,
		nil,
		"",
	)
	if selfDeactRec.Code != http.StatusForbidden {
		t.Fatalf("admin self-deactivation expected 403, got %d", selfDeactRec.Code)
	}

	// Admin deactivates customer -> customer's active JWT fails immediately on next request
	deactCustRec := doJSON(
		http.MethodPatch,
		"/api/v1/admin/users/"+loginEnv.Data.User.ID.String()+"/status",
		map[string]any{"is_active": false},
		adminLoginEnv.Data.AccessToken,
		nil,
		"",
	)
	if deactCustRec.Code != http.StatusOK {
		t.Fatalf("admin deactivate customer expected 200, got %d: %s", deactCustRec.Code, deactCustRec.Body.String())
	}

	revokedMeRec := doJSON(http.MethodGet, "/api/v1/auth/me", nil, refreshEnv.Data.AccessToken, nil, "")
	if revokedMeRec.Code != http.StatusUnauthorized {
		t.Fatalf("deactivated customer's existing JWT expected 401 immediately, got %d", revokedMeRec.Code)
	}
}

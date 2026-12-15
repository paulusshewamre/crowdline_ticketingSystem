package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

func createDisposableIntegrationDB(t *testing.T) *gorm.DB {
	t.Helper()

	baseDSN := os.Getenv("TEST_DATABASE_URL")
	if baseDSN == "" {
		baseDSN = "postgres://crowdline_test:crowdline_test_local@127.0.0.1:15432/crowdline_isolated_test?sslmode=disable"
	}

	parsedDSN, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Connect to maintenance database (`postgres` or baseDSN) to create and drop a disposable test DB.
	adminURL := *parsedDSN
	adminURL.Path = "/postgres"
	adminDB, err := database.Connect(ctx, adminURL.String(), database.PoolConfig{
		MaxOpenConns:           2,
		MaxIdleConns:           1,
		ConnMaxLifetimeMinutes: 5,
		ConnMaxIdleTimeMinutes: 2,
	})
	if err != nil {
		adminDB, err = database.Connect(ctx, baseDSN, database.PoolConfig{
			MaxOpenConns:           2,
			MaxIdleConns:           1,
			ConnMaxLifetimeMinutes: 5,
			ConnMaxIdleTimeMinutes: 2,
		})
	}
	if err != nil {
		if strings.EqualFold(os.Getenv("CI"), "true") || strings.EqualFold(os.Getenv("REQUIRE_TEST_DB"), "true") {
			t.Fatalf("PostgreSQL test database required in CI/strict mode: %v", err)
		}
		t.Skipf("PostgreSQL test database unavailable (%v); skipping Phase 4 HTTP integration test", err)
	}

	disposableDBName := "crowdline_p4_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if err := adminDB.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, disposableDBName)).Error; err != nil {
		sqlAdmin, _ := adminDB.DB()
		if sqlAdmin != nil {
			_ = sqlAdmin.Close()
		}
		t.Fatalf("CREATE DATABASE %s: %v", disposableDBName, err)
	}

	dropDisposableDB := func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_ = adminDB.WithContext(cleanupCtx).Exec(
			"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = ? AND pid <> pg_backend_pid()",
			disposableDBName,
		).Error
		_ = adminDB.WithContext(cleanupCtx).Exec(fmt.Sprintf(`DROP DATABASE IF EXISTS "%s"`, disposableDBName)).Error
		if sqlAdmin, dbErr := adminDB.DB(); dbErr == nil && sqlAdmin != nil {
			_ = sqlAdmin.Close()
		}
	}

	disposableURL := *parsedDSN
	disposableURL.Path = "/" + disposableDBName
	db, err := database.Connect(ctx, disposableURL.String(), database.PoolConfig{
		MaxOpenConns:           5,
		MaxIdleConns:           2,
		ConnMaxLifetimeMinutes: 5,
		ConnMaxIdleTimeMinutes: 2,
	})
	if err != nil {
		dropDisposableDB()
		t.Fatalf("connect disposable database %s: %v", disposableDBName, err)
	}

	t.Cleanup(func() {
		if sqlDB, dbErr := db.DB(); dbErr == nil && sqlDB != nil {
			_ = sqlDB.Close()
		}
		dropDisposableDB()
	})

	// Apply all SQL migrations to the disposable database so append-only triggers and constraints match production.
	migrationPaths, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.up.sql"))
	if err != nil || len(migrationPaths) == 0 {
		t.Fatalf("locate up migrations: paths=%v err=%v", migrationPaths, err)
	}
	sort.Strings(migrationPaths)
	for _, mPath := range migrationPaths {
		sqlBytes, readErr := os.ReadFile(mPath)
		if readErr != nil {
			t.Fatalf("read migration %s: %v", mPath, readErr)
		}
		if execErr := db.WithContext(ctx).Exec(string(sqlBytes)).Error; execErr != nil {
			t.Fatalf("apply migration %s: %v", mPath, execErr)
		}
	}

	return db
}

func TestPhase4OrganizerApprovalAndNotificationsHTTPFlow(t *testing.T) {
	db := createDisposableIntegrationDB(t)
	ctx := context.Background()

	jwtSecret := "phase4-integration-secret-0123456789abcdef"
	uploadDir := t.TempDir()

	router, err := newRouterWithOptions(RouterOptions{
		DB:                    db,
		Logger:                slog.New(slog.NewTextHandler(io.Discard, nil)),
		EnableSwagger:         false,
		CookieSecure:          false,
		JWTSecret:             jwtSecret,
		AccessTokenTTLMinutes: 15,
		RefreshTokenTTLDays:   7,
		CORSAllowedOrigins:    []string{"http://localhost:4200"},
		AuthRateLimitPerMin:   100,
		UploadDir:             uploadDir,
	})
	if err != nil {
		t.Fatalf("newRouterWithOptions: %v", err)
	}

	userRepo := repositories.NewUserRepository(db)
	jwtMgr, err := utils.NewJWTManager(jwtSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}

	suffix := uuid.NewString()[:8]
	orgUser := &models.User{
		FullName:     "Dawit Mekonnen " + suffix,
		Email:        "dawit-" + suffix + "@abebeevents.et",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoO5l9r6h9x8x8x8x8x8x8x8x8x8x8x8x8",
		Role:         models.RoleOrganizer,
		IsActive:     true,
		TokenVersion: 1,
	}
	customerUser := &models.User{
		FullName:     "Selam Customer " + suffix,
		Email:        "selam-" + suffix + "@example.et",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoO5l9r6h9x8x8x8x8x8x8x8x8x8x8x8x8",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	adminUser := &models.User{
		FullName:     "Admin Zerabruk " + suffix,
		Email:        "admin-" + suffix + "@crowdline.et",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoO5l9r6h9x8x8x8x8x8x8x8x8x8x8x8x8",
		Role:         models.RoleAdmin,
		IsActive:     true,
		TokenVersion: 1,
	}
	for _, u := range []*models.User{orgUser, customerUser, adminUser} {
		if err := userRepo.Create(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.Email, err)
		}
	}

	orgToken, _ := jwtMgr.GenerateAccessToken(orgUser.ID, orgUser.Role, 1)
	custToken, _ := jwtMgr.GenerateAccessToken(customerUser.ID, customerUser.Role, 1)
	adminToken, _ := jwtMgr.GenerateAccessToken(adminUser.ID, adminUser.Role, 1)

	doJSON := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// 1. RBAC isolation: CUSTOMER blocked from /organizers (403); ORGANIZER blocked from /admin/organizers (403)
	if w := doJSON(http.MethodGet, "/api/v1/organizers/me", custToken, nil); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for CUSTOMER on /organizers/me, got %d", w.Code)
	}
	if w := doJSON(http.MethodGet, "/api/v1/admin/organizers", orgToken, nil); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for ORGANIZER on /admin/organizers, got %d", w.Code)
	}

	// 2. Organizer has no profile initially (404), then creates PENDING profile (201)
	if w := doJSON(http.MethodGet, "/api/v1/organizers/me", orgToken, nil); w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 before organizer profile created, got %d", w.Code)
	}

	createW := doJSON(http.MethodPost, "/api/v1/organizers", orgToken, map[string]any{
		"organization_name":   "Abebe Events PLC " + suffix,
		"organization_type":   "PLC",
		"registration_number": "ET-REG-" + suffix,
		"contact_email":       "contact-" + suffix + "@abebeevents.et",
		"contact_phone":       "+251911456789",
		"address":             "Bole Sub-City, Addis Ababa",
	})
	if createW.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for organizer profile, got %d (%s)", createW.Code, createW.Body.String())
	}
	var createdEnv struct {
		Data dto.OrganizerProfileResponse `json:"data"`
	}
	_ = json.Unmarshal(createW.Body.Bytes(), &createdEnv)
	organizerProfileID := createdEnv.Data.ID

	// 3. Spoofed PDF rejected with 415; real PDF accepted with 201
	uploadMultipart := func(fileName string, payload []byte) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("document_type", "Commercial Registration License")
		fw, _ := mw.CreateFormFile("file", fileName)
		_, _ = fw.Write(payload)
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/v1/organizers/me/documents", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+orgToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	if spoofW := uploadMultipart("fake.pdf", []byte("<html>not a pdf</html>")); spoofW.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 Unsupported Media Type for spoofed PDF, got %d (%s)", spoofW.Code, spoofW.Body.String())
	}

	validPDF := []byte("%PDF-1.7\n1 0 obj << /Type /Catalog >> endobj\n")
	docW := uploadMultipart("commercial_license.pdf", validPDF)
	if docW.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for valid PDF, got %d (%s)", docW.Code, docW.Body.String())
	}
	var docEnv struct {
		Data dto.OrganizerDocumentResponse `json:"data"`
	}
	_ = json.Unmarshal(docW.Body.Bytes(), &docEnv)

	// 4. Admin lists, inspects detail, downloads private document, and rejects application
	adminDetailW := doJSON(http.MethodGet, "/api/v1/admin/organizers/"+organizerProfileID.String(), adminToken, nil)
	if adminDetailW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on AdminGetOrganizer, got %d (%s)", adminDetailW.Code, adminDetailW.Body.String())
	}

	adminDlW := doJSON(http.MethodGet, "/api/v1/admin/organizers/"+organizerProfileID.String()+"/documents/"+docEnv.Data.ID.String(), adminToken, nil)
	if adminDlW.Code != http.StatusOK || !bytes.Equal(adminDlW.Body.Bytes(), validPDF) {
		t.Fatalf("expected 200 OK binary download for admin, got %d", adminDlW.Code)
	}
	if adminDlW.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header on admin download")
	}

	rejW := doJSON(http.MethodPatch, "/api/v1/admin/organizers/"+organizerProfileID.String()+"/reject", adminToken, map[string]any{
		"reason": "Please attach your updated TIN certificate.",
	})
	if rejW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on AdminRejectOrganizer, got %d (%s)", rejW.Code, rejW.Body.String())
	}

	// 5. Organizer updates & resubmits (REJECTED -> PENDING), then Admin approves (APPROVED)
	resubW := doJSON(http.MethodPut, "/api/v1/organizers/me", orgToken, map[string]any{
		"organization_name":   "Abebe Events PLC " + suffix,
		"organization_type":   "PLC",
		"registration_number": "ET-REG-" + suffix,
		"contact_email":       "contact-" + suffix + "@abebeevents.et",
		"contact_phone":       "+251911456789",
		"address":             "Bole Sub-City, Addis Ababa",
	})
	if resubW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on resubmission PUT /me, got %d (%s)", resubW.Code, resubW.Body.String())
	}

	appW := doJSON(http.MethodPatch, "/api/v1/admin/organizers/"+organizerProfileID.String()+"/approve", adminToken, map[string]any{
		"comments": "Verified and approved.",
	})
	if appW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on AdminApproveOrganizer, got %d (%s)", appW.Code, appW.Body.String())
	}

	// 6. Verify immutable audit_logs recorded all lifecycle events in the disposable DB
	var auditCount int64
	if err := db.Table("audit_logs").Where("entity_id IN (?, ?)", organizerProfileID, docEnv.Data.ID).Count(&auditCount).Error; err != nil {
		t.Fatalf("count audit_logs: %v", err)
	}
	if auditCount != 5 {
		t.Fatalf("expected 5 immutable audit_logs rows (create, upload, reject, resubmit, approve), got %d", auditCount)
	}

	// 7. Organizer lists notifications (2 unread: REJECTED + APPROVED) and marks one read (unread_count -> 1)
	notifListW := doJSON(http.MethodGet, "/api/v1/notifications", orgToken, nil)
	if notifListW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on GET /notifications, got %d (%s)", notifListW.Code, notifListW.Body.String())
	}
	var notifEnv struct {
		Data dto.NotificationListData `json:"data"`
	}
	_ = json.Unmarshal(notifListW.Body.Bytes(), &notifEnv)
	if notifEnv.Data.UnreadCount != 2 || len(notifEnv.Data.Notifications) != 2 {
		t.Fatalf("expected 2 unread notifications, got %+v", notifEnv.Data)
	}

	markW := doJSON(http.MethodPatch, "/api/v1/notifications/"+notifEnv.Data.Notifications[0].ID.String()+"/read", orgToken, nil)
	if markW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on PATCH /notifications/:id/read, got %d (%s)", markW.Code, markW.Body.String())
	}

	afterListW := doJSON(http.MethodGet, "/api/v1/notifications", orgToken, nil)
	_ = json.Unmarshal(afterListW.Body.Bytes(), &notifEnv)
	if notifEnv.Data.UnreadCount != 1 {
		t.Fatalf("expected UnreadCount=1 after marking read, got %d", notifEnv.Data.UnreadCount)
	}
}

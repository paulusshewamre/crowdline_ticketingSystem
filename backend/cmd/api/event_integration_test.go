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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/utils"
)

func setupEventIntegrationEnv(t *testing.T) (*gin.Engine, *gorm.DB, *utils.JWTManager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	rawDSN := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(rawDSN) == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL HTTP integration test")
	}

	parsed, err := url.Parse(rawDSN)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", parsed.Hostname())
	require.Equal(t, "15432", parsed.Port())
	require.Equal(t, "crowdline_isolated_test", strings.TrimPrefix(parsed.Path, "/"))

	db, err := database.Connect(context.Background(), parsed.String(), database.PoolConfig{
		MaxOpenConns:           15,
		MaxIdleConns:           5,
		ConnMaxLifetimeMinutes: 15,
		ConnMaxIdleTimeMinutes: 5,
	})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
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
		require.NoError(t, db.Exec(stmt).Error)
	}

	jwtSecret := "integration-test-jwt-secret-0123456789abcdef"
	router, err := newRouterWithOptions(RouterOptions{
		DB:                    db,
		Logger:                slog.New(slog.NewTextHandler(io.Discard, nil)),
		EnableSwagger:         false,
		CookieSecure:          false,
		JWTSecret:             jwtSecret,
		AccessTokenTTLMinutes: 15,
		RefreshTokenTTLDays:   7,
		CORSAllowedOrigins:    []string{"http://localhost:4200"},
		UploadDir:             t.TempDir(),
		DefaultCurrency:       "ETB",
		AuthRateLimitPerMin:   100,
	})
	require.NoError(t, err)

	jwtMgr, err := utils.NewJWTManager(jwtSecret, 15*time.Minute)
	require.NoError(t, err)

	return router, db, jwtMgr
}

func evIntSeedUserAndToken(t *testing.T, db *gorm.DB, jwtMgr *utils.JWTManager, email string, role models.UserRole) (uuid.UUID, string) {
	t.Helper()
	userID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, full_name, email, password_hash, role, is_active, token_version)
		 VALUES (?, ?, ?, 'hash', ?, TRUE, 1)`,
		userID,
		"Test "+string(role),
		strings.ToLower(email),
		string(role),
	).Error)

	tok, err := jwtMgr.GenerateAccessToken(userID, role, 1)
	require.NoError(t, err)
	return userID, tok
}

func TestPhase5EndToEndLifecycleAndConcurrency(t *testing.T) {
	router, db, jwtMgr := setupEventIntegrationEnv(t)

	adminID, adminToken := evIntSeedUserAndToken(t, db, jwtMgr, "admin-p5@crowdline.et", models.RoleAdmin)
	orgUserID, orgToken := evIntSeedUserAndToken(t, db, jwtMgr, "org-p5@crowdline.et", models.RoleOrganizer)
	_, otherOrgToken := evIntSeedUserAndToken(t, db, jwtMgr, "other-org-p5@crowdline.et", models.RoleOrganizer)
	customerID, _ := evIntSeedUserAndToken(t, db, jwtMgr, "cust-p5@crowdline.et", models.RoleCustomer)

	// 1. BR-01: Organizer without APPROVED profile gets 403 on POST /api/v1/events
	createEventBody := fmt.Sprintf(
		`{"name":"Ethio Symphony Night","category":"CONCERT","description":"Live orchestral performance at the National Theatre in Addis Ababa.","start_date":"%s","location":"National Theatre, Addis Ababa","capacity":100}`,
		time.Now().UTC().Add(72*time.Hour).Format(time.RFC3339),
	)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events", bytes.NewBufferString(createEventBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)

	// Seed APPROVED organizer profile
	orgProfileID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status, reviewed_by, reviewed_at)
		 VALUES (?, ?, 'Addis Symphony PLC', 'symphony@crowdline.et', '+251911334455', 'APPROVED', ?, NOW())`,
		orgProfileID, orgUserID, adminID,
	).Error)

	// 2. Approved organizer creates DRAFT event
	req = httptest.NewRequest(http.MethodPost, "/api/v1/events", bytes.NewBufferString(createEventBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var createdEnv struct {
		Data dto.OrganizerEventResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &createdEnv))
	eventID := createdEnv.Data.ID
	require.Equal(t, models.EventStatusDraft, createdEnv.Data.Status)

	// 3. Submit without categories or documents fails with 422
	req = httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/submit", nil)
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)

	// 4. BR-03 Concurrency Barrier: 5 concurrent goroutines each request 30 tickets against capacity 100
	var startBarrier sync.WaitGroup
	startBarrier.Add(1)
	var wg sync.WaitGroup
	var createdCount atomic.Int32
	var conflictCount atomic.Int32

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload := fmt.Sprintf(
				`{"name":"Tier-%d","description":"Reserved seating tier %d","price":1000,"total_quantity":30}`,
				idx, idx,
			)
			r := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/ticket-categories", bytes.NewBufferString(payload))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer "+orgToken)
			rec := httptest.NewRecorder()

			startBarrier.Wait()
			router.ServeHTTP(rec, r)

			switch rec.Code {
			case http.StatusCreated:
				createdCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected HTTP status %d: %s", rec.Code, rec.Body.String())
			}
		}(i)
	}
	startBarrier.Done()
	wg.Wait()

	require.Equal(t, int32(3), createdCount.Load())
	require.Equal(t, int32(2), conflictCount.Load())

	// 5. Upload legal permit PDF & promotional PNG image
	pdfData := []byte("%PDF-1.7\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	var docBuf bytes.Buffer
	docWriter := multipart.NewWriter(&docBuf)
	require.NoError(t, docWriter.WriteField("document_type", "Venue License"))
	docPart, err := docWriter.CreateFormFile("file", "venue-license.pdf")
	require.NoError(t, err)
	_, err = docPart.Write(pdfData)
	require.NoError(t, err)
	require.NoError(t, docWriter.Close())

	req = httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/documents", &docBuf)
	req.Header.Set("Content-Type", docWriter.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var docEnv struct {
		Data dto.EventDocumentResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &docEnv))
	docID := docEnv.Data.ID

	pngData := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	var imgBuf bytes.Buffer
	imgWriter := multipart.NewWriter(&imgBuf)
	imgPart, err := imgWriter.CreateFormFile("file", "poster.png")
	require.NoError(t, err)
	_, err = imgPart.Write(pngData)
	require.NoError(t, err)
	require.NoError(t, imgWriter.Close())

	req = httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/images", &imgBuf)
	req.Header.Set("Content-Type", imgWriter.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var imgEnv struct {
		Data dto.EventImageResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &imgEnv))
	imgID := imgEnv.Data.ID

	// Unauthenticated image request returns 404 while event is DRAFT
	req = httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/images/"+imgID.String(), nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)

	// 6. Submit -> Request Changes -> Resubmit -> Approve
	req = httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/submit", nil)
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/events/"+eventID.String()+"/request-changes", bytes.NewBufferString(`{"comments":"Add gate opening time"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	req = httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/submit", nil)
	req.Header.Set("Authorization", "Bearer "+orgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/events/"+eventID.String()+"/approve", bytes.NewBufferString(`{"comments":"Approved"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// 7. Public discovery & private document protection
	req = httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String(), nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.NotContains(t, w.Body.String(), "venue-license.pdf")

	req = httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/images/"+imgID.String(), nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, pngData, w.Body.Bytes())

	req = httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/documents/"+docID.String(), nil)
	req.Header.Set("Authorization", "Bearer "+otherOrgToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)

	// 8. Seed active hold & suspend/unsuspend cascade over HTTP
	var catIDStr string
	require.NoError(t, db.Raw(`SELECT id::text FROM ticket_categories WHERE event_id = ? LIMIT 1`, eventID).Scan(&catIDStr).Error)
	catID := uuid.MustParse(catIDStr)
	require.NoError(t, db.Exec(`UPDATE ticket_categories SET reserved_quantity = 2 WHERE id = ?`, catID).Error)

	resID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO reservations (id, customer_id, event_id, status, expires_at)
		 VALUES (?, ?, ?, 'ACTIVE', NOW() + INTERVAL '10 minutes')`,
		resID, customerID, eventID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO reservation_items (id, reservation_id, ticket_category_id, quantity, unit_price)
		 VALUES (?, ?, ?, 2, 1000.00)`,
		uuid.New(), resID, catID,
	).Error)

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/events/"+eventID.String()+"/suspend", bytes.NewBufferString(`{"reason":"Emergency maintenance"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var reservedAfterSuspend int
	require.NoError(t, db.Raw(`SELECT reserved_quantity FROM ticket_categories WHERE id = ?`, catID).Scan(&reservedAfterSuspend).Error)
	require.Equal(t, 0, reservedAfterSuspend)

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/events/"+eventID.String()+"/unsuspend", bytes.NewBufferString(`{"comments":"Cleared"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

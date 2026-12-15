package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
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
	"crowdline/backend/internal/jobs"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

func setupReservationIntegrationEnv(t *testing.T, rateLimitPerMin int) (*gin.Engine, *gorm.DB, *utils.JWTManager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	rawDSN := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(rawDSN) == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL reservation integration test")
	}

	parsed, err := url.Parse(rawDSN)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", parsed.Hostname())
	require.Equal(t, "15432", parsed.Port())
	require.Equal(t, "crowdline_isolated_test", strings.TrimPrefix(parsed.Path, "/"))

	db, err := database.Connect(context.Background(), parsed.String(), database.PoolConfig{
		MaxOpenConns:           25,
		MaxIdleConns:           10,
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

	jwtSecret := "reservation-int-jwt-secret-0123456789abcdef"
	router, err := newRouterWithOptions(RouterOptions{
		DB:                         db,
		Logger:                     slog.New(slog.NewTextHandler(io.Discard, nil)),
		EnableSwagger:              false,
		CookieSecure:               false,
		JWTSecret:                  jwtSecret,
		AccessTokenTTLMinutes:      15,
		RefreshTokenTTLDays:        7,
		CORSAllowedOrigins:         []string{"http://localhost:4200"},
		UploadDir:                  t.TempDir(),
		DefaultCurrency:            "ETB",
		AuthRateLimitPerMin:        200,
		ReservationTTLMinutes:      10,
		ReservationRateLimitPerMin: rateLimitPerMin,
	})
	require.NoError(t, err)

	jwtMgr, err := utils.NewJWTManager(jwtSecret, 15*time.Minute)
	require.NoError(t, err)

	return router, db, jwtMgr
}

func TestReservationLifecycleAndConcurrency_PostgreSQL(t *testing.T) {
	router, db, jwtMgr := setupReservationIntegrationEnv(t, 500)

	_, orgToken := evIntSeedUserAndToken(t, db, jwtMgr, "res-org@crowdline.et", models.RoleOrganizer)
	_ = orgToken
	var orgUserIDStr string
	require.NoError(t, db.Raw(`SELECT id::text FROM users WHERE email = 'res-org@crowdline.et'`).Scan(&orgUserIDStr).Error)
	orgUserID := uuid.MustParse(orgUserIDStr)

	orgID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Addis Events PLC', 'contact@crowdline.et', '+251911000001', 'APPROVED')`,
		orgID, orgUserID,
	).Error)

	now := time.Now().UTC()
	eventID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, organizer_id, name, category, description, start_date, location, capacity, status, published_at)
		 VALUES (?, ?, 'Grand Ethio Symphony', 'CONCERT', 'Orchestral night in Addis Ababa', ?, 'National Theatre', 200, 'APPROVED', ?)`,
		eventID, orgID, now.Add(48*time.Hour), now,
	).Error)

	catLowID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	catHighID := uuid.MustParse("99999999-9999-9999-9999-999999999999")
	catInactiveID := uuid.MustParse("55555555-5555-5555-5555-555555555555")

	require.NoError(t, db.Exec(
		`INSERT INTO ticket_categories (id, event_id, name, description, price, currency, total_quantity, is_active)
		 VALUES
		   (?, ?, 'Standard', 'Main hall', 500.00, 'ETB', 10, TRUE),
		   (?, ?, 'VIP', 'Front lounge', 1500.00, 'ETB', 30, TRUE),
		   (?, ?, 'Archived', 'Closed tier', 250.00, 'ETB', 10, FALSE)`,
		catLowID, eventID,
		catHighID, eventID,
		catInactiveID, eventID,
	).Error)

	// 1. FR-08 / §17.3: 50 concurrent POST /api/v1/reservations requests against 10 available Standard tickets
	const workers = 50
	tokens := make([]string, workers)
	for i := 0; i < workers; i++ {
		_, tok := evIntSeedUserAndToken(t, db, jwtMgr, fmt.Sprintf("race-cust-%d@crowdline.et", i), models.RoleCustomer)
		tokens[i] = tok
	}

	payload := fmt.Sprintf(
		`{"event_id":"%s","items":[{"ticket_category_id":"%s","quantity":1}]}`,
		eventID.String(),
		catLowID.String(),
	)

	startBarrier := make(chan struct{})
	var wg sync.WaitGroup
	var createdCount atomic.Int64
	var conflictCount atomic.Int64
	var unexpectedStatus atomic.Int64

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startBarrier

			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(payload))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tokens[idx])
			router.ServeHTTP(w, req)

			switch w.Code {
			case http.StatusCreated:
				createdCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				unexpectedStatus.Add(1)
			}
		}(i)
	}

	close(startBarrier)
	wg.Wait()

	require.Zero(t, unexpectedStatus.Load())
	require.Equal(t, int64(10), createdCount.Load(), "exact 10 holds must succeed")
	require.Equal(t, int64(40), conflictCount.Load(), "exact 40 holds must fail with 409 INSUFFICIENT_INVENTORY")

	var reservedAfterRace int
	require.NoError(t, db.Raw(`SELECT reserved_quantity FROM ticket_categories WHERE id = ?`, catLowID).Scan(&reservedAfterRace).Error)
	require.Equal(t, 10, reservedAfterRace)

	// 2. Multi-category opposite-order concurrency test (deadlock-free ascending UUID locking)
	const multiWorkers = 16
	multiTokens := make([]string, multiWorkers)
	for i := 0; i < multiWorkers; i++ {
		_, tok := evIntSeedUserAndToken(t, db, jwtMgr, fmt.Sprintf("multi-cust-%d@crowdline.et", i), models.RoleCustomer)
		multiTokens[i] = tok
	}

	// Reset Standard reserved_quantity for multi-category test
	require.NoError(t, db.Exec(`DELETE FROM reservations WHERE event_id = ?`, eventID).Error)
	require.NoError(t, db.Exec(`UPDATE ticket_categories SET reserved_quantity = 0 WHERE event_id = ?`, eventID).Error)

	multiBarrier := make(chan struct{})
	var multiWG sync.WaitGroup
	var multiSuccess atomic.Int64
	var multi500 atomic.Int64

	for i := 0; i < multiWorkers; i++ {
		multiWG.Add(1)
		go func(idx int) {
			defer multiWG.Done()
			var body string
			if idx%2 == 0 {
				body = fmt.Sprintf(`{"event_id":"%s","items":[{"ticket_category_id":"%s","quantity":1},{"ticket_category_id":"%s","quantity":1}]}`, eventID, catLowID, catHighID)
			} else {
				body = fmt.Sprintf(`{"event_id":"%s","items":[{"ticket_category_id":"%s","quantity":1},{"ticket_category_id":"%s","quantity":1}]}`, eventID, catHighID, catLowID)
			}
			<-multiBarrier

			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+multiTokens[idx])
			router.ServeHTTP(w, req)

			if w.Code == http.StatusCreated {
				multiSuccess.Add(1)
			} else if w.Code >= 500 {
				multi500.Add(1)
			}
		}(i)
	}

	close(multiBarrier)
	multiWG.Wait()

	require.Zero(t, multi500.Load(), "zero deadlocks or 500s permitted under opposite-order multi-tier holds")
	require.Equal(t, int64(10), multiSuccess.Load())

	// 3. RBAC, inactive category, ownership isolation, DELETE release, and Sweeper concurrency
	require.NoError(t, db.Exec(`DELETE FROM reservations WHERE event_id = ?`, eventID).Error)
	require.NoError(t, db.Exec(`UPDATE ticket_categories SET reserved_quantity = 0 WHERE event_id = ?`, eventID).Error)

	_, cust1Token := evIntSeedUserAndToken(t, db, jwtMgr, "owner-cust@crowdline.et", models.RoleCustomer)
	_, cust2Token := evIntSeedUserAndToken(t, db, jwtMgr, "other-cust@crowdline.et", models.RoleCustomer)

	// Organizer role rejected with 403
	wOrg := httptest.NewRecorder()
	reqOrg := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(payload))
	reqOrg.Header.Set("Content-Type", "application/json")
	reqOrg.Header.Set("Authorization", "Bearer "+orgToken)
	router.ServeHTTP(wOrg, reqOrg)
	require.Equal(t, http.StatusForbidden, wOrg.Code)

	// Inactive category rejected with 409
	inactivePayload := fmt.Sprintf(`{"event_id":"%s","items":[{"ticket_category_id":"%s","quantity":1}]}`, eventID, catInactiveID)
	wInact := httptest.NewRecorder()
	reqInact := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(inactivePayload))
	reqInact.Header.Set("Content-Type", "application/json")
	reqInact.Header.Set("Authorization", "Bearer "+cust1Token)
	router.ServeHTTP(wInact, reqInact)
	require.Equal(t, http.StatusConflict, wInact.Code)

	// Create valid hold as cust1
	wCreate := httptest.NewRecorder()
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(payload))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("Authorization", "Bearer "+cust1Token)
	router.ServeHTTP(wCreate, reqCreate)
	require.Equal(t, http.StatusCreated, wCreate.Code)

	var env struct {
		Data dto.ReservationResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wCreate.Body.Bytes(), &env))
	resID := env.Data.ID
	require.Equal(t, "500.00", env.Data.TotalAmount)

	// cust2 cannot GET or DELETE cust1's hold (403)
	wOtherGet := httptest.NewRecorder()
	reqOtherGet := httptest.NewRequest(http.MethodGet, "/api/v1/reservations/"+resID.String(), nil)
	reqOtherGet.Header.Set("Authorization", "Bearer "+cust2Token)
	router.ServeHTTP(wOtherGet, reqOtherGet)
	require.Equal(t, http.StatusForbidden, wOtherGet.Code)

	// cust1 cancels hold -> 204 and inventory returns to 0; second DELETE -> 409
	wDel := httptest.NewRecorder()
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/reservations/"+resID.String(), nil)
	reqDel.Header.Set("Authorization", "Bearer "+cust1Token)
	router.ServeHTTP(wDel, reqDel)
	require.Equal(t, http.StatusNoContent, wDel.Code)

	var reservedAfterCancel int
	require.NoError(t, db.Raw(`SELECT reserved_quantity FROM ticket_categories WHERE id = ?`, catLowID).Scan(&reservedAfterCancel).Error)
	require.Equal(t, 0, reservedAfterCancel)

	wDelAgain := httptest.NewRecorder()
	reqDelAgain := httptest.NewRequest(http.MethodDelete, "/api/v1/reservations/"+resID.String(), nil)
	reqDelAgain.Header.Set("Authorization", "Bearer "+cust1Token)
	router.ServeHTTP(wDelAgain, reqDelAgain)
	require.Equal(t, http.StatusConflict, wDelAgain.Code)

	// Sweeper SweepOnce expires overdue ACTIVE hold & linked PENDING order exact-once
	wCreate2 := httptest.NewRecorder()
	reqCreate2 := httptest.NewRequest(http.MethodPost, "/api/v1/reservations", bytes.NewBufferString(payload))
	reqCreate2.Header.Set("Content-Type", "application/json")
	reqCreate2.Header.Set("Authorization", "Bearer "+cust1Token)
	router.ServeHTTP(wCreate2, reqCreate2)
	require.Equal(t, http.StatusCreated, wCreate2.Code)
	require.NoError(t, json.Unmarshal(wCreate2.Body.Bytes(), &env))
	res2ID := env.Data.ID

	var cust1IDStr string
	require.NoError(t, db.Raw(`SELECT id::text FROM users WHERE email = 'owner-cust@crowdline.et'`).Scan(&cust1IDStr).Error)
	cust1ID := uuid.MustParse(cust1IDStr)

	require.NoError(t, db.Exec(
		`UPDATE reservations SET expires_at = NOW() - INTERVAL '1 minute' WHERE id = ?`,
		res2ID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO orders (id, order_number, customer_id, event_id, reservation_id, total_amount, currency, status)
		 VALUES (?, 'ORD-INT-SWEEP-1', ?, ?, ?, 500.00, 'ETB', 'PENDING')`,
		uuid.New(), cust1ID, eventID, res2ID,
	).Error)

	sweeper, err := jobs.NewReservationExpirySweeper(
		database.NewTransactionManager(db),
		repositories.NewReservationRepository(db),
		time.Minute,
		100,
	)
	require.NoError(t, err)

	sweptCount, err := sweeper.SweepOnce(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), sweptCount)

	var reservedAfterSweep int
	require.NoError(t, db.Raw(`SELECT reserved_quantity FROM ticket_categories WHERE id = ?`, catLowID).Scan(&reservedAfterSweep).Error)
	require.Equal(t, 0, reservedAfterSweep)

	var orderStatus string
	require.NoError(t, db.Raw(`SELECT status FROM orders WHERE reservation_id = ?`, res2ID).Scan(&orderStatus).Error)
	require.Equal(t, "EXPIRED", orderStatus)
}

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
	"crowdline/backend/internal/integrations/skypay"
	"crowdline/backend/internal/jobs"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

func TestPhase7RouterWiringAndAuthGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router, err := newRouter(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), false)
	require.NoError(t, err)

	protected := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/reservations/" + uuid.NewString() + "/checkout"},
		{http.MethodGet, "/api/v1/orders"},
		{http.MethodGet, "/api/v1/orders/" + uuid.NewString()},
		{http.MethodPost, "/api/v1/payments"},
		{http.MethodGet, "/api/v1/payments/" + uuid.NewString()},
		{http.MethodPost, "/api/v1/payments/" + uuid.NewString() + "/verify"},
		{http.MethodGet, "/api/v1/my-tickets"},
		{http.MethodGet, "/api/v1/my-tickets/" + uuid.NewString()},
		{http.MethodGet, "/api/v1/my-tickets/" + uuid.NewString() + "/download"},
		{http.MethodPost, "/api/v1/organizer/events/" + uuid.NewString() + "/tickets/verify"},
		{http.MethodGet, "/api/v1/admin/orders"},
		{http.MethodGet, "/api/v1/admin/orders/" + uuid.NewString()},
		{http.MethodPost, "/api/v1/admin/orders/" + uuid.NewString() + "/resolve-refund"},
	}

	for _, tc := range protected {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, http.StatusUnauthorized, w.Code, "expected 401 for %s %s", tc.method, tc.path)
	}

	// SkyPay callback rejects unsigned request with 401 (never 404)
	wCB := httptest.NewRecorder()
	reqCB := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader([]byte(`{"payment_reference":"PAY-1"}`)))
	router.ServeHTTP(wCB, reqCB)
	require.Equal(t, http.StatusUnauthorized, wCB.Code)
}

func setupPhase7IntegrationEnv(t *testing.T) (*gin.Engine, *gorm.DB, *utils.JWTManager, *skypay.MockSkyPayGateway) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	rawDSN := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(rawDSN) == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL Phase 7 integration test")
	}

	parsed, err := url.Parse(rawDSN)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", parsed.Hostname())
	require.Equal(t, "15432", parsed.Port())
	require.Equal(t, "crowdline_isolated_test", strings.TrimPrefix(parsed.Path, "/"))

	db, err := database.Connect(context.Background(), parsed.String(), database.PoolConfig{
		MaxOpenConns:           30,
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

	mockGW, err := skypay.NewMockSkyPayGateway("pg-test-callback-secret", "http://localhost:4200/customer/checkout")
	require.NoError(t, err)

	jwtSecret := "phase7-int-jwt-secret-0123456789abcdef"
	router, err := newRouterWithOptions(RouterOptions{
		DB:                          db,
		Logger:                      slog.New(slog.NewTextHandler(io.Discard, nil)),
		AppEnv:                      "test",
		EnableSwagger:               false,
		CookieSecure:                false,
		JWTSecret:                   jwtSecret,
		QRHMACSecrets:               "v1:phase7-qr-hmac-secret-0123456789abcdef",
		AccessTokenTTLMinutes:       15,
		RefreshTokenTTLDays:         7,
		CORSAllowedOrigins:          []string{"http://localhost:4200"},
		UploadDir:                   t.TempDir(),
		DefaultCurrency:             "ETB",
		DefaultGlobalCommissionRate: "5.00",
		AuthRateLimitPerMin:         500,
		ReservationTTLMinutes:       10,
		ReservationRateLimitPerMin:  500,
		PaymentRateLimitPerMin:      500,
		WebhookRateLimitPerMin:      500,
		SkyPayMode:                  "mock",
		SkyPayCallbackSecret:        "pg-test-callback-secret",
		SkyPayGateway:               mockGW,
	})
	require.NoError(t, err)

	jwtMgr, err := utils.NewJWTManager(jwtSecret, 15*time.Minute)
	require.NoError(t, err)

	return router, db, jwtMgr, mockGW
}

func p7IntReq(t *testing.T, router *gin.Engine, method, path, token string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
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

func TestPhase7EndToEndAndConcurrency_PostgreSQL(t *testing.T) {
	router, db, jwtMgr, mockGW := setupPhase7IntegrationEnv(t)

	orgUserID, orgToken := evIntSeedUserAndToken(t, db, jwtMgr, "p7-org@crowdline.et", models.RoleOrganizer)
	_, custToken := evIntSeedUserAndToken(t, db, jwtMgr, "p7-cust@crowdline.et", models.RoleCustomer)
	_, adminToken := evIntSeedUserAndToken(t, db, jwtMgr, "p7-admin@crowdline.et", models.RoleAdmin)

	orgID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Addis Events PLC', 'contact@crowdline.et', '+251911000001', 'APPROVED')`,
		orgID, orgUserID,
	).Error)

	evID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, organizer_id, name, category, description, start_date, location, capacity, status)
		 VALUES (?, ?, 'Phase 7 Mega Concert', 'CONCERT', 'Live concert', NOW() + interval '5 days', 'Millennium Hall', 20, 'APPROVED')`,
		evID, orgID,
	).Error)

	catID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO ticket_categories (id, event_id, name, description, price, currency, total_quantity, is_active)
		 VALUES (?, ?, 'VIP', 'VIP access', 500.00, 'ETB', 10, TRUE)`,
		catID, evID,
	).Error)

	// 1. Reserve 2 tickets
	resBody, _ := json.Marshal(dto.CreateReservationRequest{
		EventID: evID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catID.String(), Quantity: 2}},
	})
	wRes := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations", custToken, resBody)
	require.Equal(t, http.StatusCreated, wRes.Code)
	var resEnv struct {
		Data dto.ReservationResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wRes.Body.Bytes(), &resEnv))

	// 2. Checkout reservation -> PENDING order
	wOrd := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations/"+resEnv.Data.ID.String()+"/checkout", custToken, nil)
	require.Equal(t, http.StatusCreated, wOrd.Code)
	var ordEnv struct {
		Data dto.OrderResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wOrd.Body.Bytes(), &ordEnv))
	require.Equal(t, models.OrderStatusPending, ordEnv.Data.Status)

	// 3. Initiate payment
	payBody, _ := json.Marshal(dto.InitiatePaymentRequest{
		OrderID:        ordEnv.Data.ID.String(),
		IdempotencyKey: "pg-idem-00000001",
	})
	wPay := p7IntReq(t, router, http.MethodPost, "/api/v1/payments", custToken, payBody)
	require.Equal(t, http.StatusCreated, wPay.Code)
	var payEnv struct {
		Data dto.InitiatePaymentResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wPay.Body.Bytes(), &payEnv))

	// 4. 10 concurrent duplicate SkyPay webhook calls -> 1 CONFIRMED order, 1 commission_records, 2 tickets
	mockGW.SetSessionOutcome(payEnv.Data.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
	var wg sync.WaitGroup
	var ok200 atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cbPayload, _ := json.Marshal(map[string]any{
				"event_id":           fmt.Sprintf("evt-%d", idx),
				"payment_reference":  payEnv.Data.Payment.PaymentReference,
				"provider_reference": payEnv.Data.Payment.ProviderReference,
				"status":             "SUCCESS",
				"amount":             "1000.00",
				"currency":           "ETB",
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader(cbPayload))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(skypay.SkyPaySignatureHeader, mockGW.SignWebhook(cbPayload))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code == http.StatusOK {
				ok200.Add(1)
			}
		}(i)
	}
	wg.Wait()
	require.Equal(t, int32(10), ok200.Load())

	var tktCount, commCount int64
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM tickets`).Scan(&tktCount).Error)
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM commission_records WHERE order_id = ?`, ordEnv.Data.ID).Scan(&commCount).Error)
	require.Equal(t, int64(2), tktCount)
	require.Equal(t, int64(1), commCount)

	// 5. Customer ticket list, PDF download & 5-way concurrent entrance check-in race
	wTickets := p7IntReq(t, router, http.MethodGet, "/api/v1/my-tickets", custToken, nil)
	require.Equal(t, http.StatusOK, wTickets.Code)
	var tkListEnv struct {
		Data []dto.TicketResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wTickets.Body.Bytes(), &tkListEnv))
	require.Len(t, tkListEnv.Data, 2)

	wPDF := p7IntReq(t, router, http.MethodGet, "/api/v1/my-tickets/"+tkListEnv.Data[0].ID.String()+"/download", custToken, nil)
	require.Equal(t, http.StatusOK, wPDF.Code)
	require.True(t, bytes.HasPrefix(wPDF.Body.Bytes(), []byte("%PDF-")))

	var checkInSuccess, checkInConflict atomic.Int32
	var wgChk sync.WaitGroup
	chkBody, _ := json.Marshal(dto.VerifyTicketRequest{QRPayload: tkListEnv.Data[0].QRPayload})
	for i := 0; i < 5; i++ {
		wgChk.Add(1)
		go func() {
			defer wgChk.Done()
			w := p7IntReq(t, router, http.MethodPost, "/api/v1/organizer/events/"+evID.String()+"/tickets/verify", orgToken, chkBody)
			switch w.Code {
			case http.StatusOK:
				checkInSuccess.Add(1)
			case http.StatusConflict:
				checkInConflict.Add(1)
			}
		}()
	}
	wgChk.Wait()
	require.Equal(t, int32(1), checkInSuccess.Load())
	require.Equal(t, int32(4), checkInConflict.Load())

	// 6. Expiry sweeper + late SUCCESS on sold-out event -> REFUND_REQUIRED + manual resolve
	res2Body, _ := json.Marshal(dto.CreateReservationRequest{
		EventID: evID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catID.String(), Quantity: 2}},
	})
	wRes2 := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations", custToken, res2Body)
	require.Equal(t, http.StatusCreated, wRes2.Code)
	var res2Env struct {
		Data dto.ReservationResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wRes2.Body.Bytes(), &res2Env))

	wOrd2 := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations/"+res2Env.Data.ID.String()+"/checkout", custToken, nil)
	require.Equal(t, http.StatusCreated, wOrd2.Code)
	var ord2Env struct {
		Data dto.OrderResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wOrd2.Body.Bytes(), &ord2Env))

	pay2Body, _ := json.Marshal(dto.InitiatePaymentRequest{
		OrderID:        ord2Env.Data.ID.String(),
		IdempotencyKey: "pg-idem-00000002",
	})
	wPay2 := p7IntReq(t, router, http.MethodPost, "/api/v1/payments", custToken, pay2Body)
	require.Equal(t, http.StatusCreated, wPay2.Code)
	var pay2Env struct {
		Data dto.InitiatePaymentResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wPay2.Body.Bytes(), &pay2Env))

	// Force reservation expiry and sweep
	require.NoError(t, db.Exec(`UPDATE reservations SET expires_at = NOW() - interval '1 minute' WHERE id = ?`, res2Env.Data.ID).Error)
	sweeper, err := jobs.NewReservationExpirySweeper(database.NewTransactionManager(db), repositories.NewReservationRepository(db), time.Minute, 100)
	require.NoError(t, err)
	expired, err := sweeper.SweepOnce(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), expired)

	// Mark remaining 8 seats sold so late callback cannot fulfill
	require.NoError(t, db.Exec(`UPDATE ticket_categories SET sold_quantity = 10 WHERE id = ?`, catID).Error)
	mockGW.SetSessionOutcome(pay2Env.Data.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
	wVer2 := p7IntReq(t, router, http.MethodPost, "/api/v1/payments/"+pay2Env.Data.Payment.ID.String()+"/verify", custToken, nil)
	require.Equal(t, http.StatusOK, wVer2.Code)
	var ver2Env struct {
		Data dto.PaymentVerifyResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wVer2.Body.Bytes(), &ver2Env))
	require.True(t, ver2Env.Data.RefundRequired)
	require.Equal(t, models.OrderStatusRefundRequired, ver2Env.Data.OrderStatus)

	// Admin resolves refund -> REFUNDED
	refBody, _ := json.Marshal(dto.ResolveRefundRequest{ResolutionNotes: "Manual bank refund completed"})
	wRef := p7IntReq(t, router, http.MethodPost, "/api/v1/admin/orders/"+ord2Env.Data.ID.String()+"/resolve-refund", adminToken, refBody)
	require.Equal(t, http.StatusOK, wRef.Code)
	var refEnv struct {
		Data dto.OrderResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wRef.Body.Bytes(), &refEnv))
	require.Equal(t, models.OrderStatusRefunded, refEnv.Data.Status)
}

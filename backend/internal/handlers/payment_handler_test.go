package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

type stubPaymentService struct {
	initFn     func(ctx context.Context, customerID uuid.UUID, req dto.InitiatePaymentRequest, ip *string) (*dto.InitiatePaymentResponse, error)
	getFn      func(ctx context.Context, actorID uuid.UUID, role models.UserRole, payID uuid.UUID) (*dto.PaymentResponse, error)
	verifyFn   func(ctx context.Context, actorID uuid.UUID, role models.UserRole, payID uuid.UUID, ip *string) (*dto.PaymentVerifyResponse, error)
	callbackFn func(ctx context.Context, headers http.Header, rawBody []byte, ip *string) error
}

func (s *stubPaymentService) InitiatePayment(ctx context.Context, cid uuid.UUID, req dto.InitiatePaymentRequest, ip *string) (*dto.InitiatePaymentResponse, error) {
	return s.initFn(ctx, cid, req, ip)
}
func (s *stubPaymentService) GetPayment(ctx context.Context, aid uuid.UUID, role models.UserRole, pid uuid.UUID) (*dto.PaymentResponse, error) {
	return s.getFn(ctx, aid, role, pid)
}
func (s *stubPaymentService) VerifyPayment(ctx context.Context, aid uuid.UUID, role models.UserRole, pid uuid.UUID, ip *string) (*dto.PaymentVerifyResponse, error) {
	return s.verifyFn(ctx, aid, role, pid, ip)
}
func (s *stubPaymentService) HandleSkyPayCallback(ctx context.Context, headers http.Header, rawBody []byte, ip *string) error {
	return s.callbackFn(ctx, headers, rawBody, ip)
}

func TestPaymentHandlerEndpointsAndCallbackSizeLimit(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	custID := uuid.New()
	ordID := uuid.New()
	payID := uuid.New()
	now := time.Now().UTC()

	samplePay := dto.PaymentResponse{
		ID:               payID,
		OrderID:          ordID,
		Provider:         models.PaymentProviderSkyPay,
		PaymentReference: "PAY-2026-00001111",
		IdempotencyKey:   "idem-12345678",
		Amount:           "500.00",
		Currency:         "ETB",
		Status:           models.PaymentStatusPending,
		CreatedAt:        now,
	}

	callbackCalls := 0
	svc := &stubPaymentService{
		initFn: func(_ context.Context, cid uuid.UUID, req dto.InitiatePaymentRequest, _ *string) (*dto.InitiatePaymentResponse, error) {
			require.Equal(t, custID, cid)
			return &dto.InitiatePaymentResponse{
				Payment:     samplePay,
				CheckoutURL: "http://localhost:4200/customer/checkout?mock_ref=PAY-2026-00001111",
				OrderStatus: models.OrderStatusPending,
			}, nil
		},
		getFn: func(_ context.Context, aid uuid.UUID, _ models.UserRole, pid uuid.UUID) (*dto.PaymentResponse, error) {
			require.Equal(t, payID, pid)
			return &samplePay, nil
		},
		verifyFn: func(_ context.Context, aid uuid.UUID, _ models.UserRole, pid uuid.UUID, _ *string) (*dto.PaymentVerifyResponse, error) {
			require.Equal(t, payID, pid)
			cp := samplePay
			cp.Status = models.PaymentStatusSuccess
			return &dto.PaymentVerifyResponse{
				Payment:       cp,
				OrderStatus:   models.OrderStatusConfirmed,
				TicketsIssued: 2,
			}, nil
		},
		callbackFn: func(_ context.Context, headers http.Header, rawBody []byte, _ *string) error {
			callbackCalls++
			if headers.Get("X-SkyPay-Signature") != "valid-sig" {
				return domain.NewError(domain.ErrUnauthorized, "INVALID_WEBHOOK_SIGNATURE", "Invalid webhook signature", nil)
			}
			return nil
		},
	}

	h := NewPaymentHandler(svc)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, custID)
		c.Set(middleware.ContextKeyUserRole, models.RoleCustomer)
		c.Next()
	})
	r.POST("/api/v1/payments", h.InitiatePayment)
	r.GET("/api/v1/payments/:id", h.GetPayment)
	r.POST("/api/v1/payments/:id/verify", h.VerifyPayment)
	r.POST("/api/v1/payments/skypay/callback", h.SkyPayCallback)

	// Initiate 201
	initBody, _ := json.Marshal(dto.InitiatePaymentRequest{OrderID: ordID.String(), IdempotencyKey: "idem-12345678"})
	wInit := httptest.NewRecorder()
	reqInit := httptest.NewRequest(http.MethodPost, "/api/v1/payments", bytes.NewReader(initBody))
	reqInit.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(wInit, reqInit)
	require.Equal(t, http.StatusCreated, wInit.Code)

	// Get 200
	wGet := httptest.NewRecorder()
	r.ServeHTTP(wGet, httptest.NewRequest(http.MethodGet, "/api/v1/payments/"+payID.String(), nil))
	require.Equal(t, http.StatusOK, wGet.Code)

	// Verify 200
	wVer := httptest.NewRecorder()
	r.ServeHTTP(wVer, httptest.NewRequest(http.MethodPost, "/api/v1/payments/"+payID.String()+"/verify", nil))
	require.Equal(t, http.StatusOK, wVer.Code)

	// Callback oversized (>1 MiB) -> 413 PAYLOAD_TOO_LARGE BEFORE signature check
	oversized := bytes.Repeat([]byte("a"), int(maxCallbackBytes)+1)
	wBig := httptest.NewRecorder()
	reqBig := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader(oversized))
	r.ServeHTTP(wBig, reqBig)
	require.Equal(t, http.StatusRequestEntityTooLarge, wBig.Code)
	require.Equal(t, 0, callbackCalls)

	// Callback invalid sig -> 401
	wBadSig := httptest.NewRecorder()
	reqBadSig := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader([]byte(`{"payment_reference":"PAY-1"}`)))
	reqBadSig.Header.Set("X-SkyPay-Signature", "bad")
	r.ServeHTTP(wBadSig, reqBadSig)
	require.Equal(t, http.StatusUnauthorized, wBadSig.Code)

	// Callback valid -> 200 {"status":"ok"}
	wOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader([]byte(`{"payment_reference":"PAY-1"}`)))
	reqOK.Header.Set("X-SkyPay-Signature", "valid-sig")
	r.ServeHTTP(wOK, reqOK)
	require.Equal(t, http.StatusOK, wOK.Code)
	require.Contains(t, wOK.Body.String(), `"status":"ok"`)
}

package skypay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func signTestWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestMockSkyPayGatewayIdempotencyContextAndWebhookValidation(t *testing.T) {
	_, err := NewMockSkyPayGateway("", "")
	require.Error(t, err)

	gw, err := NewMockSkyPayGateway("test-callback-secret", "http://localhost:4200/customer/checkout")
	require.NoError(t, err)
	ctx := context.Background()

	req := InitiateRequest{
		OrderID:          "ord-1",
		OrderNumber:      "ORD-2026-0001",
		PaymentReference: "PAY-2026-0001",
		IdempotencyKey:   "idem-key-1",
		Amount:           "1500.00",
		Currency:         "ETB",
	}

	init1, err := gw.InitiatePayment(ctx, req)
	require.NoError(t, err)
	require.NotEmpty(t, init1.ProviderReference)

	// Same idempotency key + same payload returns original provider reference
	init2, err := gw.InitiatePayment(ctx, req)
	require.NoError(t, err)
	require.Equal(t, init1.ProviderReference, init2.ProviderReference)

	// Reusing same idempotency key with altered amount returns conflict
	conflictReq := req
	conflictReq.Amount = "2500.00"
	_, err = gw.InitiatePayment(ctx, conflictReq)
	require.ErrorIs(t, err, ErrIdempotencyConflict)

	// Context cancellation is distinct from timeout
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = gw.InitiatePayment(cancelCtx, InitiateRequest{
		OrderID:          "ord-2",
		PaymentReference: "PAY-2026-0002",
		IdempotencyKey:   "idem-key-2",
		Amount:           "500.00",
		Currency:         "ETB",
	})
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, ErrGatewayTimeout)

	// Valid signed webhook passes and duplicate replay is rejected
	gw.SetSessionOutcome("PAY-2026-0001", ProviderStatusSuccess, "")
	rawPayload := []byte(`{"event_id":"evt-1","payment_reference":"PAY-2026-0001","provider_reference":"SKY-MOCK-000001","status":"SUCCESS","amount":"1500.00","currency":"ETB"}`)
	headers := http.Header{}
	headers.Set(SkyPaySignatureHeader, gw.SignWebhook(rawPayload))

	ev, err := gw.ParseAndVerifyWebhook(headers, rawPayload)
	require.NoError(t, err)
	require.Equal(t, "PAY-2026-0001", ev.PaymentReference)

	_, err = gw.ParseAndVerifyWebhook(headers, rawPayload)
	require.ErrorIs(t, err, ErrDuplicateWebhookEvent)

	// Malformed webhook payload rejected
	badBody := []byte(`{"payment_reference":"PAY-2026-0001","status":"BOGUS","amount":"not-a-money","currency":"ETB"}`)
	badHeaders := http.Header{}
	badHeaders.Set(SkyPaySignatureHeader, gw.SignWebhook(badBody))
	_, err = gw.ParseAndVerifyWebhook(badHeaders, badBody)
	require.ErrorIs(t, err, ErrInvalidWebhookPayload)

	// Invalid signature rejected
	badHeaders.Set(SkyPaySignatureHeader, "deadbeef")
	_, err = gw.ParseAndVerifyWebhook(badHeaders, rawPayload)
	require.ErrorIs(t, err, ErrInvalidWebhookSignature)

	// Concurrent safety under -race
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = gw.VerifyPayment(ctx, "PAY-2026-0001")
		}()
	}
	wg.Wait()
}

func TestHTTPSkyPayGatewayFlowsAndStatuses(t *testing.T) {
	const secret = "live-test-callback-secret"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/payments/initiate":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider_reference": "SKY-LIVE-100",
				"checkout_url":       "https://checkout.skypay.example/pay/100",
				"status":             "PENDING",
			})
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/payments/PAY%2F2026%2F1/verify":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"payment_reference":  "PAY/2026/1",
				"provider_reference": "SKY-LIVE-100",
				"amount":             "1500.00",
				"currency":           "ETB",
				"status":             "SUCCESS",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/payments/REJ-1/verify":
			w.WriteHeader(http.StatusBadRequest)
		case r.Method == http.MethodGet && r.URL.Path == "/payments/ERR-1/verify":
			w.WriteHeader(http.StatusInternalServerError)
		case r.Method == http.MethodGet && r.URL.Path == "/payments/RED-1/verify":
			w.Header().Set("Location", "https://example.com/redirect")
			w.WriteHeader(http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/payments/SLOW-1/verify":
			time.Sleep(80 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	gw, err := NewHTTPSkyPayGateway(HTTPConfig{
		BaseURL:              srv.URL,
		MerchantID:           "merchant-1",
		APIKey:               "api-key-1",
		CallbackSecret:       secret,
		AllowedCheckoutHosts: []string{"checkout.skypay.example"},
		Timeout:              200 * time.Millisecond,
	})
	require.NoError(t, err)

	initResp, err := gw.InitiatePayment(context.Background(), InitiateRequest{
		OrderID:          "ord-1",
		OrderNumber:      "ORD-2026-100",
		PaymentReference: "PAY-2026-100",
		IdempotencyKey:   "idem-100",
		Amount:           "1500.00",
		Currency:         "ETB",
	})
	require.NoError(t, err)
	require.Equal(t, "SKY-LIVE-100", initResp.ProviderReference)
	require.Equal(t, "https://checkout.skypay.example/pay/100", initResp.CheckoutURL)

	verResp, err := gw.VerifyPayment(context.Background(), "PAY/2026/1")
	require.NoError(t, err)
	require.Equal(t, ProviderStatusSuccess, verResp.Status)
	require.Equal(t, "PAY/2026/1", verResp.PaymentReference)

	_, err = gw.VerifyPayment(context.Background(), "REJ-1")
	require.ErrorIs(t, err, ErrGatewayRejected)

	_, err = gw.VerifyPayment(context.Background(), "ERR-1")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrGatewayRejected)

	_, err = gw.VerifyPayment(context.Background(), "RED-1")
	require.Error(t, err)

	slowGW, err := NewHTTPSkyPayGateway(HTTPConfig{
		BaseURL:        srv.URL,
		MerchantID:     "merchant-1",
		APIKey:         "api-key-1",
		CallbackSecret: secret,
		Timeout:        20 * time.Millisecond,
	})
	require.NoError(t, err)
	_, err = slowGW.VerifyPayment(context.Background(), "SLOW-1")
	require.ErrorIs(t, err, ErrGatewayTimeout)

	// Reject checkout URL outside allowlist
	badHostSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"provider_reference": "SKY-LIVE-200",
			"checkout_url":       "https://evil.example/phish",
			"status":             "PENDING",
		})
	}))
	defer badHostSrv.Close()

	strictGW, err := NewHTTPSkyPayGateway(HTTPConfig{
		BaseURL:              badHostSrv.URL,
		MerchantID:           "merchant-1",
		APIKey:               "api-key-1",
		CallbackSecret:       secret,
		AllowedCheckoutHosts: []string{"checkout.skypay.example"},
	})
	require.NoError(t, err)
	_, err = strictGW.InitiatePayment(context.Background(), InitiateRequest{
		PaymentReference: "PAY-2026-200",
		Amount:           "500.00",
		Currency:         "ETB",
	})
	require.ErrorIs(t, err, ErrUnsafeCheckoutURL)

	// Webhook signature & payload verification on HTTP gateway
	whBody := []byte(`{"event_id":"wh-1","payment_reference":"PAY/2026/1","provider_reference":"SKY-LIVE-100","status":"SUCCESS","amount":"1500.00","currency":"ETB"}`)
	whHeaders := http.Header{}
	whHeaders.Set(SkyPaySignatureHeader, signTestWebhook(secret, whBody))
	parsedWH, err := gw.ParseAndVerifyWebhook(whHeaders, whBody)
	require.NoError(t, err)
	require.Equal(t, "wh-1", parsedWH.EventID)
}

package skypay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const SkyPaySignatureHeader = "X-SkyPay-Signature"

var (
	currencyPattern     = regexp.MustCompile(`^[A-Z]{3}$`)
	decimalMoneyPattern = regexp.MustCompile(`^\d+\.\d{2}$`)
)

type mockSession struct {
	paymentReference  string
	providerReference string
	amount            string
	currency          string
	status            ProviderStatus
	failureReason     string
}

type mockIdempotencyRecord struct {
	fingerprint string
	response    InitiateResponse
}

// MockSkyPayGateway simulates SkyPay checkout initiation, payment verification,
// and signed webhook callbacks for development and test environments.
type MockSkyPayGateway struct {
	mu            sync.RWMutex
	webhookSecret []byte
	checkoutBase  string
	forceTimeout  bool
	forceReject   bool
	defaultStatus ProviderStatus
	sessions      map[string]mockSession
	idempotency   map[string]mockIdempotencyRecord
	seenWebhooks  map[string]struct{}
	seq           int
}

func NewMockSkyPayGateway(webhookSecret string, checkoutBase string) (*MockSkyPayGateway, error) {
	if strings.TrimSpace(webhookSecret) == "" {
		return nil, fmt.Errorf("skypay webhook secret is required")
	}
	if strings.TrimSpace(checkoutBase) == "" {
		checkoutBase = "http://localhost:4200/customer/checkout"
	}
	return &MockSkyPayGateway{
		webhookSecret: []byte(webhookSecret),
		checkoutBase:  strings.TrimRight(strings.TrimSpace(checkoutBase), "/"),
		defaultStatus: ProviderStatusPending,
		sessions:      make(map[string]mockSession),
		idempotency:   make(map[string]mockIdempotencyRecord),
		seenWebhooks:  make(map[string]struct{}),
	}, nil
}

func (g *MockSkyPayGateway) SetSimulateTimeout(enabled bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.forceTimeout = enabled
}

func (g *MockSkyPayGateway) SetSimulateRejection(enabled bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.forceReject = enabled
}

func (g *MockSkyPayGateway) SetSessionOutcome(paymentRef string, status ProviderStatus, failureReason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	sess, ok := g.sessions[paymentRef]
	if !ok {
		return
	}
	sess.status = status
	sess.failureReason = failureReason
	g.sessions[paymentRef] = sess
}

func requestFingerprint(req InitiateRequest) string {
	return strings.Join([]string{
		strings.TrimSpace(req.OrderID),
		strings.TrimSpace(req.PaymentReference),
		strings.TrimSpace(req.Amount),
		strings.ToUpper(strings.TrimSpace(req.Currency)),
	}, "|")
}

func cloneInitiateResponse(resp InitiateResponse) *InitiateResponse {
	cp := resp
	if resp.RawPayload != nil {
		raw := append(json.RawMessage(nil), (*resp.RawPayload)...)
		cp.RawPayload = &raw
	}
	return &cp
}

func (g *MockSkyPayGateway) InitiatePayment(ctx context.Context, req InitiateRequest) (*InitiateResponse, error) {
	if err := ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: %v", ErrGatewayTimeout, err)
		}
		return nil, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.forceTimeout {
		return nil, fmt.Errorf("%w: mock initiation timed out", ErrGatewayTimeout)
	}
	if g.forceReject {
		return nil, fmt.Errorf("%w: mock gateway rejected payment initiation", ErrGatewayRejected)
	}

	fp := requestFingerprint(req)
	idemKey := strings.TrimSpace(req.IdempotencyKey)
	if idemKey != "" {
		if existing, ok := g.idempotency[idemKey]; ok {
			if existing.fingerprint != fp {
				return nil, fmt.Errorf("%w: idempotency key %q", ErrIdempotencyConflict, idemKey)
			}
			return cloneInitiateResponse(existing.response), nil
		}
	}

	g.seq++
	provRef := fmt.Sprintf("SKY-MOCK-%06d", g.seq)
	sess := mockSession{
		paymentReference:  req.PaymentReference,
		providerReference: provRef,
		amount:            req.Amount,
		currency:          strings.ToUpper(strings.TrimSpace(req.Currency)),
		status:            g.defaultStatus,
	}
	g.sessions[req.PaymentReference] = sess

	q := url.Values{}
	q.Set("mock_ref", req.PaymentReference)
	checkoutURL := fmt.Sprintf("%s?%s", g.checkoutBase, q.Encode())

	rawBytes, _ := json.Marshal(map[string]any{
		"payment_reference":  req.PaymentReference,
		"provider_reference": provRef,
		"checkout_url":       checkoutURL,
		"status":             sess.status,
	})
	raw := json.RawMessage(rawBytes)

	resp := InitiateResponse{
		ProviderReference: provRef,
		CheckoutURL:       checkoutURL,
		Status:            sess.status,
		RawPayload:        &raw,
	}

	if idemKey != "" {
		g.idempotency[idemKey] = mockIdempotencyRecord{
			fingerprint: fp,
			response:    *cloneInitiateResponse(resp),
		}
	}

	return &resp, nil
}

func (g *MockSkyPayGateway) VerifyPayment(ctx context.Context, paymentReference string) (*VerifyResponse, error) {
	if err := ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: %v", ErrGatewayTimeout, err)
		}
		return nil, err
	}

	g.mu.RLock()
	defer g.mu.RUnlock()

	if g.forceTimeout {
		return nil, fmt.Errorf("%w: mock verification timed out", ErrGatewayTimeout)
	}

	sess, ok := g.sessions[paymentReference]
	if !ok {
		return nil, fmt.Errorf("%w: unknown payment reference %s", ErrGatewayRejected, paymentReference)
	}

	rawBytes, _ := json.Marshal(map[string]any{
		"payment_reference":  sess.paymentReference,
		"provider_reference": sess.providerReference,
		"amount":             sess.amount,
		"currency":           sess.currency,
		"status":             sess.status,
		"failure_reason":     sess.failureReason,
	})
	raw := json.RawMessage(rawBytes)

	return &VerifyResponse{
		PaymentReference:  sess.paymentReference,
		ProviderReference: sess.providerReference,
		Amount:            sess.amount,
		Currency:          sess.currency,
		Status:            sess.status,
		FailureReason:     sess.failureReason,
		VerifiedAt:        time.Now().UTC(),
		RawPayload:        &raw,
	}, nil
}

// SignWebhook computes a hex-encoded HMAC-SHA256 signature for a webhook payload.
func (g *MockSkyPayGateway) SignWebhook(rawBody []byte) string {
	g.mu.RLock()
	secret := g.webhookSecret
	g.mu.RUnlock()

	mac := hmac.New(sha256.New, secret)
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

func (g *MockSkyPayGateway) ParseAndVerifyWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	sigHex := strings.TrimSpace(headers.Get(SkyPaySignatureHeader))
	if sigHex == "" {
		return nil, ErrInvalidWebhookSignature
	}

	providedBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return nil, ErrInvalidWebhookSignature
	}

	g.mu.RLock()
	secret := g.webhookSecret
	g.mu.RUnlock()

	mac := hmac.New(sha256.New, secret)
	mac.Write(rawBody)
	expectedBytes := mac.Sum(nil)

	if !hmac.Equal(providedBytes, expectedBytes) {
		return nil, ErrInvalidWebhookSignature
	}

	var body struct {
		EventID           string         `json:"event_id"`
		PaymentReference  string         `json:"payment_reference"`
		ProviderReference string         `json:"provider_reference"`
		Status            ProviderStatus `json:"status"`
		Amount            string         `json:"amount"`
		Currency          string         `json:"currency"`
		FailureReason     string         `json:"failure_reason"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}

	event, err := validateAndNormalizeWebhook(
		body.EventID,
		body.PaymentReference,
		body.ProviderReference,
		body.Status,
		body.Amount,
		body.Currency,
		body.FailureReason,
		rawBody,
	)
	if err != nil {
		return nil, err
	}

	replayKey := webhookReplayKey(event)
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, seen := g.seenWebhooks[replayKey]; seen {
		return nil, ErrDuplicateWebhookEvent
	}
	g.seenWebhooks[replayKey] = struct{}{}

	return event, nil
}

func validateAndNormalizeWebhook(
	eventID string,
	paymentRef string,
	providerRef string,
	status ProviderStatus,
	amount string,
	currency string,
	failureReason string,
	rawBody []byte,
) (*WebhookEvent, error) {
	pRef := strings.TrimSpace(paymentRef)
	if pRef == "" {
		return nil, fmt.Errorf("%w: payment_reference is required", ErrInvalidWebhookPayload)
	}
	if !status.Valid() {
		return nil, fmt.Errorf("%w: invalid provider status %q", ErrInvalidWebhookPayload, status)
	}
	normCurr := strings.ToUpper(strings.TrimSpace(currency))
	if !currencyPattern.MatchString(normCurr) {
		return nil, fmt.Errorf("%w: invalid currency %q", ErrInvalidWebhookPayload, currency)
	}
	normAmt := strings.TrimSpace(amount)
	if !decimalMoneyPattern.MatchString(normAmt) {
		return nil, fmt.Errorf("%w: invalid amount %q", ErrInvalidWebhookPayload, amount)
	}
	if _, err := strconv.ParseInt(strings.ReplaceAll(normAmt, ".", ""), 10, 64); err != nil {
		return nil, fmt.Errorf("%w: unparseable amount %q", ErrInvalidWebhookPayload, amount)
	}
	normProvRef := strings.TrimSpace(providerRef)
	if status == ProviderStatusSuccess && normProvRef == "" {
		return nil, fmt.Errorf("%w: provider_reference is required for SUCCESS webhook", ErrInvalidWebhookPayload)
	}

	rawCopy := append(json.RawMessage(nil), rawBody...)
	return &WebhookEvent{
		EventID:           strings.TrimSpace(eventID),
		PaymentReference:  pRef,
		ProviderReference: normProvRef,
		Status:            status,
		Amount:            normAmt,
		Currency:          normCurr,
		FailureReason:     strings.TrimSpace(failureReason),
		RawPayload:        &rawCopy,
	}, nil
}

func webhookReplayKey(ev *WebhookEvent) string {
	if ev.EventID != "" {
		return "evt:" + ev.EventID
	}
	var raw []byte
	if ev.RawPayload != nil {
		raw = *ev.RawPayload
	}
	sum := sha256.Sum256(raw)
	return "body:" + hex.EncodeToString(sum[:])
}

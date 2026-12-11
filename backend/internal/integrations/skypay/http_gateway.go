package skypay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type HTTPConfig struct {
	BaseURL              string
	MerchantID           string
	APIKey               string
	CallbackSecret       string
	AllowedCheckoutHosts []string
	AllowInsecureDevURL  bool
	Timeout              time.Duration
}

// HTTPSkyPayGateway implements PaymentGateway over HTTP with explicit timeout,
// strict 2xx response checking, checkout URL validation, and constant-time webhook checks.
type HTTPSkyPayGateway struct {
	cfg          HTTPConfig
	httpClient   *http.Client
	mu           sync.Mutex
	seenWebhooks map[string]struct{}
}

func NewHTTPSkyPayGateway(cfg HTTPConfig) (*HTTPSkyPayGateway, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("skypay base URL is required")
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, fmt.Errorf("skypay API key is required")
	}
	if strings.TrimSpace(cfg.CallbackSecret) == "" {
		return nil, fmt.Errorf("skypay callback secret is required")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")

	allowed := make([]string, 0, len(cfg.AllowedCheckoutHosts))
	for _, h := range cfg.AllowedCheckoutHosts {
		clean := strings.ToLower(strings.TrimSpace(h))
		if clean != "" {
			allowed = append(allowed, clean)
		}
	}
	cfg.AllowedCheckoutHosts = allowed

	return &HTTPSkyPayGateway{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		seenWebhooks: make(map[string]struct{}),
	}, nil
}

func (g *HTTPSkyPayGateway) validateCheckoutURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: malformed URL", ErrUnsafeCheckoutURL)
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", fmt.Errorf("%w: missing URL host", ErrUnsafeCheckoutURL)
	}

	switch parsed.Scheme {
	case "https":
	case "http":
		if !g.cfg.AllowInsecureDevURL || (host != "localhost" && host != "127.0.0.1") {
			return "", fmt.Errorf("%w: scheme must be https", ErrUnsafeCheckoutURL)
		}
	default:
		return "", fmt.Errorf("%w: unsupported scheme %q", ErrUnsafeCheckoutURL, parsed.Scheme)
	}

	if len(g.cfg.AllowedCheckoutHosts) > 0 {
		matched := false
		for _, allowedHost := range g.cfg.AllowedCheckoutHosts {
			if host == allowedHost || strings.HasSuffix(host, "."+allowedHost) {
				matched = true
				break
			}
		}
		if !matched {
			return "", fmt.Errorf("%w: host %q is not allowlisted", ErrUnsafeCheckoutURL, host)
		}
	}

	return parsed.String(), nil
}

func (g *HTTPSkyPayGateway) InitiatePayment(ctx context.Context, req InitiateRequest) (*InitiateResponse, error) {
	payloadBytes, err := json.Marshal(map[string]any{
		"merchant_id":       g.cfg.MerchantID,
		"order_id":          req.OrderID,
		"order_number":      req.OrderNumber,
		"payment_reference": req.PaymentReference,
		"idempotency_key":   req.IdempotencyKey,
		"amount":            req.Amount,
		"currency":          req.Currency,
		"callback_url":      req.CallbackURL,
		"return_url":        req.ReturnURL,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal skypay initiate request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.BaseURL+"/payments/initiate", bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("build skypay initiate request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+g.cfg.APIKey)
	if strings.TrimSpace(req.IdempotencyKey) != "" {
		httpReq.Header.Set("Idempotency-Key", strings.TrimSpace(req.IdempotencyKey))
	}

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		if isTimeoutErr(err) {
			return nil, fmt.Errorf("%w: %v", ErrGatewayTimeout, err)
		}
		return nil, fmt.Errorf("skypay initiate request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read skypay initiate response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return nil, fmt.Errorf("%w: HTTP %d", ErrGatewayRejected, resp.StatusCode)
		}
		return nil, fmt.Errorf("skypay initiate unexpected HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		ProviderReference string         `json:"provider_reference"`
		CheckoutURL       string         `json:"checkout_url"`
		Status            ProviderStatus `json:"status"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: decode skypay initiate response: %v", ErrInvalidWebhookPayload, err)
	}

	safeCheckoutURL, err := g.validateCheckoutURL(parsed.CheckoutURL)
	if err != nil {
		return nil, err
	}

	raw := json.RawMessage(append([]byte(nil), body...))
	status := parsed.Status
	if status == "" {
		status = ProviderStatusPending
	}
	if !status.Valid() {
		return nil, fmt.Errorf("%w: invalid provider status %q", ErrInvalidWebhookPayload, status)
	}

	return &InitiateResponse{
		ProviderReference: strings.TrimSpace(parsed.ProviderReference),
		CheckoutURL:       safeCheckoutURL,
		Status:            status,
		RawPayload:        &raw,
	}, nil
}

func (g *HTTPSkyPayGateway) VerifyPayment(ctx context.Context, paymentReference string) (*VerifyResponse, error) {
	escapedRef := url.PathEscape(strings.TrimSpace(paymentReference))
	endpoint := fmt.Sprintf("%s/payments/%s/verify", g.cfg.BaseURL, escapedRef)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build skypay verify request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+g.cfg.APIKey)

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		if isTimeoutErr(err) {
			return nil, fmt.Errorf("%w: %v", ErrGatewayTimeout, err)
		}
		return nil, fmt.Errorf("skypay verify request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read skypay verify response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return nil, fmt.Errorf("%w: HTTP %d", ErrGatewayRejected, resp.StatusCode)
		}
		return nil, fmt.Errorf("skypay verify unexpected HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		PaymentReference  string         `json:"payment_reference"`
		ProviderReference string         `json:"provider_reference"`
		Amount            string         `json:"amount"`
		Currency          string         `json:"currency"`
		Status            ProviderStatus `json:"status"`
		FailureReason     string         `json:"failure_reason"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: decode skypay verify response: %v", ErrInvalidWebhookPayload, err)
	}

	ref := strings.TrimSpace(parsed.PaymentReference)
	if ref == "" {
		ref = strings.TrimSpace(paymentReference)
	}
	if !parsed.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid provider status %q", ErrInvalidWebhookPayload, parsed.Status)
	}

	raw := json.RawMessage(append([]byte(nil), body...))
	return &VerifyResponse{
		PaymentReference:  ref,
		ProviderReference: strings.TrimSpace(parsed.ProviderReference),
		Amount:            strings.TrimSpace(parsed.Amount),
		Currency:          strings.ToUpper(strings.TrimSpace(parsed.Currency)),
		Status:            parsed.Status,
		FailureReason:     strings.TrimSpace(parsed.FailureReason),
		VerifiedAt:        time.Now().UTC(),
		RawPayload:        &raw,
	}, nil
}

func (g *HTTPSkyPayGateway) ParseAndVerifyWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	sigHex := strings.TrimSpace(headers.Get(SkyPaySignatureHeader))
	if sigHex == "" {
		return nil, ErrInvalidWebhookSignature
	}

	providedBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return nil, ErrInvalidWebhookSignature
	}

	mac := hmac.New(sha256.New, []byte(g.cfg.CallbackSecret))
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

func isTimeoutErr(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

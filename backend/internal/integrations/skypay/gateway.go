package skypay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

var (
	ErrGatewayTimeout          = errors.New("skypay gateway timeout")
	ErrGatewayRejected         = errors.New("skypay gateway rejected request")
	ErrIdempotencyConflict     = errors.New("skypay idempotency key reused with different parameters")
	ErrUnsafeCheckoutURL       = errors.New("skypay checkout URL failed security validation")
	ErrInvalidWebhookSignature = errors.New("invalid skypay webhook signature")
	ErrInvalidWebhookPayload   = errors.New("invalid skypay webhook payload")
	ErrDuplicateWebhookEvent   = errors.New("duplicate skypay webhook event")
)

type ProviderStatus string

const (
	ProviderStatusPending   ProviderStatus = "PENDING"
	ProviderStatusSuccess   ProviderStatus = "SUCCESS"
	ProviderStatusFailed    ProviderStatus = "FAILED"
	ProviderStatusCancelled ProviderStatus = "CANCELLED"
)

func (s ProviderStatus) Valid() bool {
	switch s {
	case ProviderStatusPending, ProviderStatusSuccess, ProviderStatusFailed, ProviderStatusCancelled:
		return true
	default:
		return false
	}
}

type InitiateRequest struct {
	OrderID          string
	OrderNumber      string
	PaymentReference string
	IdempotencyKey   string
	Amount           string
	Currency         string
	CallbackURL      string
	ReturnURL        string
}

type InitiateResponse struct {
	ProviderReference string
	CheckoutURL       string
	Status            ProviderStatus
	RawPayload        *json.RawMessage
}

type VerifyResponse struct {
	PaymentReference  string
	ProviderReference string
	Amount            string
	Currency          string
	Status            ProviderStatus
	FailureReason     string
	VerifiedAt        time.Time
	RawPayload        *json.RawMessage
}

type WebhookEvent struct {
	EventID           string
	PaymentReference  string
	ProviderReference string
	Status            ProviderStatus
	Amount            string
	Currency          string
	FailureReason     string
	RawPayload        *json.RawMessage
}

type PaymentGateway interface {
	InitiatePayment(ctx context.Context, req InitiateRequest) (*InitiateResponse, error)
	VerifyPayment(ctx context.Context, paymentReference string) (*VerifyResponse, error)
	ParseAndVerifyWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error)
}

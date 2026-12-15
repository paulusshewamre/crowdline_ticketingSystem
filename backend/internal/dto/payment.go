package dto

import (
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

type InitiatePaymentRequest struct {
	OrderID        string `json:"order_id" binding:"required,uuid"`
	IdempotencyKey string `json:"idempotency_key" binding:"required,min=8,max=150"`
}

type PaymentResponse struct {
	ID                uuid.UUID            `json:"id"`
	OrderID           uuid.UUID            `json:"order_id"`
	Provider          string               `json:"provider"`
	PaymentReference  string               `json:"payment_reference"`
	ProviderReference *string              `json:"provider_reference,omitempty"`
	IdempotencyKey    string               `json:"idempotency_key"`
	Amount            string               `json:"amount"`
	Currency          string               `json:"currency"`
	Status            models.PaymentStatus `json:"status"`
	FailureReason     *string              `json:"failure_reason,omitempty"`
	VerifiedAt        *time.Time           `json:"verified_at,omitempty"`
	CreatedAt         time.Time            `json:"created_at"`
}

type InitiatePaymentResponse struct {
	Payment     PaymentResponse    `json:"payment"`
	CheckoutURL string             `json:"checkout_url,omitempty"`
	OrderStatus models.OrderStatus `json:"order_status"`
}

type PaymentVerifyResponse struct {
	Payment        PaymentResponse    `json:"payment"`
	OrderStatus    models.OrderStatus `json:"order_status"`
	TicketsIssued  int                `json:"tickets_issued"`
	RefundRequired bool               `json:"refund_required"`
}

func ToPaymentResponse(p *models.Payment) PaymentSummaryResponse {
	var verifiedAt *time.Time
	if p.VerifiedAt != nil {
		t := p.VerifiedAt.UTC()
		verifiedAt = &t
	}
	return PaymentSummaryResponse{
		ID:                p.ID,
		OrderID:           p.OrderID,
		Provider:          p.Provider,
		PaymentReference:  p.PaymentReference,
		ProviderReference: p.ProviderReference,
		IdempotencyKey:    p.IdempotencyKey,
		Amount:            p.Amount,
		Currency:          p.Currency,
		Status:            p.Status,
		FailureReason:     p.FailureReason,
		VerifiedAt:        verifiedAt,
		CreatedAt:         p.CreatedAt.UTC(),
	}
}

func ToPaymentDetailResponse(p *models.Payment) PaymentResponse {
	var verifiedAt *time.Time
	if p.VerifiedAt != nil {
		t := p.VerifiedAt.UTC()
		verifiedAt = &t
	}
	return PaymentResponse{
		ID:                p.ID,
		OrderID:           p.OrderID,
		Provider:          p.Provider,
		PaymentReference:  p.PaymentReference,
		ProviderReference: p.ProviderReference,
		IdempotencyKey:    p.IdempotencyKey,
		Amount:            p.Amount,
		Currency:          p.Currency,
		Status:            p.Status,
		FailureReason:     p.FailureReason,
		VerifiedAt:        verifiedAt,
		CreatedAt:         p.CreatedAt.UTC(),
	}
}

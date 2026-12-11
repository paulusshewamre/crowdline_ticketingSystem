package handlers

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"daftech/backend/internal/domain"
	"daftech/backend/internal/dto"
	"daftech/backend/internal/integrations/skypay"
	"daftech/backend/internal/middleware"
	"daftech/backend/internal/models"
)

const maxCallbackBytes int64 = 1 << 20

// PaymentService defines SkyPay payment initiation, retrieval, verification, and callback operations (FR-11, DEC-30).
type PaymentService interface {
	InitiatePayment(ctx context.Context, customerID uuid.UUID, req dto.InitiatePaymentRequest, ipAddress *string) (*dto.InitiatePaymentResponse, error)
	GetPayment(ctx context.Context, actorID uuid.UUID, actorRole models.UserRole, paymentID uuid.UUID) (*dto.PaymentResponse, error)
	VerifyPayment(ctx context.Context, actorID uuid.UUID, actorRole models.UserRole, paymentID uuid.UUID, ipAddress *string) (*dto.PaymentVerifyResponse, error)
	HandleSkyPayCallback(ctx context.Context, headers http.Header, rawBody []byte, ipAddress *string) error
}

// PaymentHandler exposes Phase 7 SkyPay payment HTTP endpoints (§15.4).
type PaymentHandler struct {
	paymentService PaymentService
	mockGateway    *skypay.MockSkyPayGateway
}

// NewPaymentHandler constructs a PaymentHandler. mockGateway may be nil in live/production mode.
func NewPaymentHandler(paymentService PaymentService, mockGateway ...*skypay.MockSkyPayGateway) *PaymentHandler {
	var mg *skypay.MockSkyPayGateway
	if len(mockGateway) > 0 {
		mg = mockGateway[0]
	}
	return &PaymentHandler{
		paymentService: paymentService,
		mockGateway:    mg,
	}
}

// InitiatePayment godoc
// @Summary Initiate a SkyPay payment session for a PENDING order
// @Tags Payments
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.InitiatePaymentRequest true "Order ID and idempotency key"
// @Success 201 {object} dto.SuccessResponse{data=dto.InitiatePaymentResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Failure 502 {object} dto.ErrorResponse
// @Failure 504 {object} dto.ErrorResponse
// @Router /api/v1/payments [post]
func (h *PaymentHandler) InitiatePayment(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.InitiatePaymentRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := h.paymentService.InitiatePayment(c.Request.Context(), customerID, req, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, resp)
}

// GetPayment godoc
// @Summary Read-only retrieval of a payment attempt's current status
// @Tags Payments
// @Security BearerAuth
// @Produce json
// @Param id path string true "Payment UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.PaymentResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/payments/{id} [get]
func (h *PaymentHandler) GetPayment(c *gin.Context) {
	actorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}
	actorRole, _ := middleware.GetAuthUserRole(c)

	paymentID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || paymentID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_PAYMENT_ID",
			"Payment ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	payment, err := h.paymentService.GetPayment(c.Request.Context(), actorID, actorRole, paymentID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, payment)
}

// VerifyPayment godoc
// @Summary Trigger server-side SkyPay status verification and atomic order/ticket reconciliation
// @Tags Payments
// @Security BearerAuth
// @Produce json
// @Param id path string true "Payment UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.PaymentVerifyResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Failure 502 {object} dto.ErrorResponse
// @Failure 504 {object} dto.ErrorResponse
// @Router /api/v1/payments/{id}/verify [post]
func (h *PaymentHandler) VerifyPayment(c *gin.Context) {
	actorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}
	actorRole, _ := middleware.GetAuthUserRole(c)

	paymentID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || paymentID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_PAYMENT_ID",
			"Payment ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	resp, err := h.paymentService.VerifyPayment(c.Request.Context(), actorID, actorRole, paymentID, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, resp)
}

// SkyPayCallback godoc
// @Summary Receive and verify asynchronous SkyPay payment webhook callbacks
// @Tags Payments
// @Accept json
// @Produce json
// @Param X-SkyPay-Signature header string true "HMAC-SHA256 hex signature over raw request body"
// @Success 200 {object} map[string]string
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 413 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /api/v1/payments/skypay/callback [post]
func (h *PaymentHandler) SkyPayCallback(c *gin.Context) {
	if c.Request.Body == nil {
		RespondError(c, http.StatusBadRequest, "INVALID_WEBHOOK_PAYLOAD", "Callback body is required", nil)
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCallbackBytes+1))
	if err != nil {
		RespondDomainError(c, err)
		return
	}
	if int64(len(rawBody)) > maxCallbackBytes {
		RespondDomainError(c, domain.ErrPayloadTooLarge)
		return
	}

	if err := h.paymentService.HandleSkyPayCallback(c.Request.Context(), c.Request.Header, rawBody, clientIPPointer(c)); err != nil {
		RespondDomainError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

type mockOutcomeRequest struct {
	Status        string `json:"status" binding:"required"`
	FailureReason string `json:"failure_reason"`
}

// MockCompletePayment allows authenticated customers in non-production mock mode to simulate
// SkyPay gateway outcomes (SUCCESS, FAILED, CANCELLED) on their own payment before calling /verify.
func (h *PaymentHandler) MockCompletePayment(c *gin.Context) {
	if h.mockGateway == nil {
		RespondError(c, http.StatusNotFound, "NOT_FOUND", "Mock SkyPay endpoint is disabled", nil)
		return
	}

	actorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}
	actorRole, _ := middleware.GetAuthUserRole(c)

	paymentID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || paymentID == uuid.Nil {
		RespondError(c, http.StatusBadRequest, "INVALID_PAYMENT_ID", "Payment ID must be a valid UUID", nil)
		return
	}

	var req mockOutcomeRequest
	if !bindJSON(c, &req) {
		return
	}

	targetStatus := skypay.ProviderStatus(strings.ToUpper(strings.TrimSpace(req.Status)))
	if targetStatus != skypay.ProviderStatusSuccess &&
		targetStatus != skypay.ProviderStatusFailed &&
		targetStatus != skypay.ProviderStatusCancelled {
		RespondError(c, http.StatusBadRequest, "INVALID_PROVIDER_STATUS", "Status must be SUCCESS, FAILED, or CANCELLED", nil)
		return
	}

	payment, err := h.paymentService.GetPayment(c.Request.Context(), actorID, actorRole, paymentID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	h.mockGateway.SetSessionOutcome(payment.PaymentReference, targetStatus, strings.TrimSpace(req.FailureReason))

	resp, err := h.paymentService.VerifyPayment(c.Request.Context(), actorID, actorRole, paymentID, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, resp)
}

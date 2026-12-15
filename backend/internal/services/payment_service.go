package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/skypay"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type PaymentService struct {
	txManager            repositories.TransactionManager
	userRepo             repositories.UserRepository
	orgRepo              repositories.OrganizerRepository
	eventRepo            repositories.EventRepository
	resRepo              repositories.ReservationRepository
	orderRepo            repositories.OrderRepository
	paymentRepo          repositories.PaymentRepository
	ticketRepo           repositories.TicketRepository
	commissionRepo       repositories.CommissionRepository
	notifRepo            repositories.NotificationRepository
	auditRepo            repositories.AuditLogRepository
	gateway              skypay.PaymentGateway
	qrSigner             *utils.QRSigner
	defaultCommissionBps int64
	defaultCurrency      string
	callbackURL          string
	returnBaseURL        string
	logger               *slog.Logger
	now                  func() time.Time
}

type PaymentServiceConfig struct {
	DefaultCommissionRate string
	DefaultCurrency       string
	CallbackURL           string
	ReturnBaseURL         string
}

func NewPaymentService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	orgRepo repositories.OrganizerRepository,
	eventRepo repositories.EventRepository,
	resRepo repositories.ReservationRepository,
	orderRepo repositories.OrderRepository,
	paymentRepo repositories.PaymentRepository,
	ticketRepo repositories.TicketRepository,
	commissionRepo repositories.CommissionRepository,
	notifRepo repositories.NotificationRepository,
	auditRepo repositories.AuditLogRepository,
	gateway skypay.PaymentGateway,
	qrSigner *utils.QRSigner,
	cfg PaymentServiceConfig,
) (*PaymentService, error) {
	if txManager == nil || userRepo == nil || eventRepo == nil || resRepo == nil ||
		orderRepo == nil || paymentRepo == nil || ticketRepo == nil || commissionRepo == nil ||
		notifRepo == nil || auditRepo == nil || gateway == nil || qrSigner == nil {
		return nil, fmt.Errorf("all PaymentService dependencies are required")
	}

	rateStr := strings.TrimSpace(cfg.DefaultCommissionRate)
	if rateStr == "" {
		rateStr = "0.00"
	}
	bps, err := dto.ParseRateBasisPoints(rateStr)
	if err != nil {
		return nil, fmt.Errorf("invalid default commission rate: %w", err)
	}

	curr := strings.ToUpper(strings.TrimSpace(cfg.DefaultCurrency))
	if curr == "" {
		curr = "ETB"
	}

	return &PaymentService{
		txManager:            txManager,
		userRepo:             userRepo,
		orgRepo:              orgRepo,
		eventRepo:            eventRepo,
		resRepo:              resRepo,
		orderRepo:            orderRepo,
		paymentRepo:          paymentRepo,
		ticketRepo:           ticketRepo,
		commissionRepo:       commissionRepo,
		notifRepo:            notifRepo,
		auditRepo:            auditRepo,
		gateway:              gateway,
		qrSigner:             qrSigner,
		defaultCommissionBps: bps,
		defaultCurrency:      curr,
		callbackURL:          strings.TrimSpace(cfg.CallbackURL),
		returnBaseURL:        strings.TrimRight(strings.TrimSpace(cfg.ReturnBaseURL), "/"),
		logger:               slog.Default(),
		now:                  time.Now,
	}, nil
}

func (s *PaymentService) SetLogger(l *slog.Logger) {
	if l != nil {
		s.logger = l
	}
}

func (s *PaymentService) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

// GetPayment returns read-only payment status for the owning customer or an admin (DEC-30).
func (s *PaymentService) GetPayment(
	ctx context.Context,
	actorID uuid.UUID,
	actorRole models.UserRole,
	paymentID uuid.UUID,
) (*dto.PaymentResponse, error) {
	if actorID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if paymentID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_PAYMENT_ID", "Invalid payment ID", nil)
	}

	actor, err := s.userRepo.GetByID(ctx, actorID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}
	if !actor.IsActive {
		return nil, domain.NewError(domain.ErrForbidden, "ACCOUNT_DEACTIVATED", "Your account has been deactivated", nil)
	}

	payment, err := s.paymentRepo.GetByID(ctx, paymentID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "PAYMENT_NOT_FOUND", "Payment not found", nil)
		}
		return nil, err
	}

	order, err := s.orderRepo.GetByID(ctx, payment.OrderID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
		}
		return nil, err
	}
	if actorRole != models.RoleAdmin && actor.Role != models.RoleAdmin && order.CustomerID != actorID {
		return nil, domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not have permission to view this payment", nil)
	}

	resp := dto.ToPaymentDetailResponse(payment)
	return &resp, nil
}

// InitiatePayment persists an INITIATING payment row before calling SkyPay (DEC-30)
// and enforces idempotency and canonical lock ordering (users -> events -> orders -> payments -> reservations).
func (s *PaymentService) InitiatePayment(
	ctx context.Context,
	customerID uuid.UUID,
	req dto.InitiatePaymentRequest,
	ipAddress *string,
) (*dto.InitiatePaymentResponse, error) {
	if customerID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	orderID, err := uuid.Parse(strings.TrimSpace(req.OrderID))
	if err != nil || orderID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_ORDER_ID", "Invalid order ID", nil)
	}
	idemKey := strings.TrimSpace(req.IdempotencyKey)
	if len(idemKey) < 8 || len(idemKey) > 150 {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_IDEMPOTENCY_KEY", "Idempotency key must be between 8 and 150 characters", nil)
	}

	// Unlocked lookup to obtain immutable EventID so lock order remains strictly events -> orders.
	orderMeta, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
		}
		return nil, err
	}

	var paymentRow *models.Payment
	var orderRow *models.Order

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		user, err := s.userRepo.GetByIDForUpdate(txCtx, customerID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.ErrUnauthorized
			}
			return err
		}
		if !user.IsActive {
			return domain.NewError(domain.ErrForbidden, "ACCOUNT_DEACTIVATED", "Your account has been deactivated", nil)
		}
		if user.Role != models.RoleCustomer {
			return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "Only customer accounts can initiate payments", nil)
		}

		// Canonical lock order: users -> events -> orders -> payments (id ASC) -> reservations
		event, err := s.eventRepo.GetByIDForUpdate(txCtx, orderMeta.EventID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "EVENT_NOT_FOUND", "Event not found", nil)
			}
			return err
		}

		order, err := s.orderRepo.GetByIDForUpdate(txCtx, orderID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
			}
			return err
		}
		if order.CustomerID != customerID {
			return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not own this order", nil)
		}

		if _, err := s.paymentRepo.LockByOrderIDForUpdate(txCtx, order.ID); err != nil {
			return err
		}

		res, err := s.resRepo.GetByIDForUpdate(txCtx, order.ReservationID)
		if err != nil {
			return err
		}

		if event.Status == models.EventStatusSuspended {
			return domain.NewError(domain.ErrConflict, "EVENT_SUSPENDED", "Event is suspended", nil)
		}
		if event.Status != models.EventStatusApproved {
			return domain.NewError(domain.ErrConflict, "EVENT_NOT_PURCHASABLE", "Event is not purchasable", nil)
		}
		if !event.StartDate.After(now) {
			return domain.NewError(domain.ErrConflict, "EVENT_NOT_PURCHASABLE", "Event has already started", nil)
		}

		// Check idempotency key first
		if existing, idemErr := s.paymentRepo.GetByOrderIDAndIdempotencyKey(txCtx, order.ID, idemKey); idemErr == nil {
			switch existing.Status {
			case models.PaymentStatusPending:
				paymentRow = existing
				orderRow = order
				return nil
			case models.PaymentStatusInitiationUnknown:
				return domain.NewError(
					domain.ErrConflict,
					"INITIATION_UNKNOWN_RECONCILE_REQUIRED",
					"Previous payment attempt had an uncertain network state; verify payment status first",
					map[string]any{
						"payment_id":        existing.ID.String(),
						"payment_reference": existing.PaymentReference,
					},
				)
			default:
				return domain.NewError(
					domain.ErrConflict,
					"IDEMPOTENCY_KEY_ALREADY_USED",
					fmt.Sprintf("Idempotency key already completed in %s status", existing.Status),
					nil,
				)
			}
		} else if !errors.Is(idemErr, domain.ErrNotFound) {
			return idemErr
		}

		// Ensure no other in-flight payment exists on this order
		if inFlight, infErr := s.paymentRepo.GetInFlightByOrderIDForUpdate(txCtx, order.ID); infErr == nil && inFlight != nil {
			return domain.NewError(
				domain.ErrConflict,
				"PAYMENT_ALREADY_IN_PROGRESS",
				"Another payment attempt is already in progress for this order",
				map[string]any{
					"payment_id": inFlight.ID.String(),
					"status":     inFlight.Status,
				},
			)
		} else if infErr != nil && !errors.Is(infErr, domain.ErrNotFound) {
			return infErr
		}

		if order.Status != models.OrderStatusPending {
			return domain.NewError(
				domain.ErrConflict,
				"INVALID_ORDER_STATE",
				fmt.Sprintf("Order in %s status cannot accept new payments", order.Status),
				nil,
			)
		}
		if res.Status != models.ReservationStatusActive || !res.ExpiresAt.After(now) {
			return domain.NewError(
				domain.ErrConflict,
				"RESERVATION_EXPIRED",
				"Reservation hold is no longer active",
				nil,
			)
		}

		if strings.ToUpper(strings.TrimSpace(order.Currency)) != s.defaultCurrency {
			return domain.NewError(
				domain.ErrConflict,
				"CURRENCY_MISMATCH",
				fmt.Sprintf("Order currency %s does not match platform currency %s", order.Currency, s.defaultCurrency),
				nil,
			)
		}

		payRef, err := utils.GeneratePaymentReference(now)
		if err != nil {
			return err
		}

		p := &models.Payment{
			ID:               uuid.New(),
			OrderID:          order.ID,
			Provider:         models.PaymentProviderSkyPay,
			PaymentReference: payRef,
			IdempotencyKey:   idemKey,
			Amount:           order.TotalAmount,
			Currency:         order.Currency,
			Status:           models.PaymentStatusInitiating,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := s.paymentRepo.Create(txCtx, p); err != nil {
			return err
		}

		paymentRow = p
		orderRow = order
		return nil
	})
	if err != nil {
		return nil, err
	}

	if paymentRow.Status == models.PaymentStatusPending {
		return &dto.InitiatePaymentResponse{
			Payment:     dto.ToPaymentDetailResponse(paymentRow),
			CheckoutURL: extractCheckoutURL(paymentRow.RawProviderPayload),
			OrderStatus: orderRow.Status,
		}, nil
	}

	returnURL := ""
	if s.returnBaseURL != "" {
		returnURL = fmt.Sprintf("%s/%s?order_id=%s&payment_id=%s", s.returnBaseURL, orderRow.ReservationID, orderRow.ID, paymentRow.ID)
	}

	initResp, gwErr := s.gateway.InitiatePayment(ctx, skypay.InitiateRequest{
		OrderID:          orderRow.ID.String(),
		OrderNumber:      orderRow.OrderNumber,
		PaymentReference: paymentRow.PaymentReference,
		IdempotencyKey:   paymentRow.IdempotencyKey,
		Amount:           paymentRow.Amount,
		Currency:         paymentRow.Currency,
		CallbackURL:      s.callbackURL,
		ReturnURL:        returnURL,
	})
	if gwErr != nil {
		if errors.Is(gwErr, skypay.ErrGatewayTimeout) {
			if mErr := s.markInitiationUnknown(ctx, paymentRow.ID, ipAddress, gwErr.Error()); mErr != nil {
				s.logger.Error("failed to mark payment INITIATION_UNKNOWN", slog.String("payment_id", paymentRow.ID.String()), slog.String("error", mErr.Error()))
			}
			return nil, domain.NewError(
				domain.ErrGatewayTimeout,
				"PAYMENT_INITIATION_UNKNOWN",
				"Payment provider timed out during initiation; verify payment status before retrying",
				map[string]any{
					"payment_id":        paymentRow.ID.String(),
					"payment_reference": paymentRow.PaymentReference,
				},
			)
		}
		if errors.Is(gwErr, skypay.ErrGatewayRejected) || errors.Is(gwErr, skypay.ErrIdempotencyConflict) {
			if fErr := s.applyFailedPaymentTX3(ctx, paymentRow.ID, gwErr.Error(), nil, ipAddress); fErr != nil {
				s.logger.Error("failed to apply TX3 after gateway rejection", slog.String("payment_id", paymentRow.ID.String()), slog.String("error", fErr.Error()))
			}
			return nil, domain.NewError(domain.ErrBadGateway, "PAYMENT_REJECTED", "Payment gateway rejected the payment request", nil)
		}
		if mErr := s.markInitiationUnknown(ctx, paymentRow.ID, ipAddress, gwErr.Error()); mErr != nil {
			s.logger.Error("failed to mark payment INITIATION_UNKNOWN", slog.String("payment_id", paymentRow.ID.String()), slog.String("error", mErr.Error()))
		}
		return nil, domain.NewError(
			domain.ErrBadGateway,
			"PAYMENT_GATEWAY_ERROR",
			"Unable to reach payment gateway",
			map[string]any{
				"payment_id":        paymentRow.ID.String(),
				"payment_reference": paymentRow.PaymentReference,
			},
		)
	}

	var updatedPayment *models.Payment
	var checkoutURL string
	if initResp != nil {
		checkoutURL = initResp.CheckoutURL
		var provRefPtr *string
		if strings.TrimSpace(initResp.ProviderReference) != "" {
			pr := strings.TrimSpace(initResp.ProviderReference)
			provRefPtr = &pr
		}
		err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
			p, uErr := s.paymentRepo.UpdateInitiationResult(
				txCtx,
				paymentRow.ID,
				models.PaymentStatusPending,
				provRefPtr,
				initResp.RawPayload,
			)
			if uErr != nil {
				return uErr
			}
			updatedPayment = p
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	if updatedPayment == nil {
		updatedPayment = paymentRow
	}

	return &dto.InitiatePaymentResponse{
		Payment:     dto.ToPaymentDetailResponse(updatedPayment),
		CheckoutURL: checkoutURL,
		OrderStatus: orderRow.Status,
	}, nil
}

// VerifyPayment verifies payment state server-to-server with SkyPay and executes TX2 or TX3.
func (s *PaymentService) VerifyPayment(
	ctx context.Context,
	actorID uuid.UUID,
	actorRole models.UserRole,
	paymentID uuid.UUID,
	ipAddress *string,
) (*dto.PaymentVerifyResponse, error) {
	if actorID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if paymentID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_PAYMENT_ID", "Invalid payment ID", nil)
	}

	actor, err := s.userRepo.GetByID(ctx, actorID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}
	if !actor.IsActive {
		return nil, domain.NewError(domain.ErrForbidden, "ACCOUNT_DEACTIVATED", "Your account has been deactivated", nil)
	}

	payment, err := s.paymentRepo.GetByID(ctx, paymentID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "PAYMENT_NOT_FOUND", "Payment not found", nil)
		}
		return nil, err
	}

	order, err := s.orderRepo.GetByID(ctx, payment.OrderID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
		}
		return nil, err
	}
	if actorRole != models.RoleAdmin && actor.Role != models.RoleAdmin && order.CustomerID != actorID {
		return nil, domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not have permission to verify this payment", nil)
	}

	return s.verifyAndReconcileByReference(ctx, payment.PaymentReference, &actorID, ipAddress)
}

// HandleSkyPayCallback verifies the HMAC signature, performs a server-to-server VerifyPayment check,
// and applies TX2 or TX3 idempotently.
func (s *PaymentService) HandleSkyPayCallback(
	ctx context.Context,
	headers http.Header,
	rawBody []byte,
	ipAddress *string,
) error {
	event, err := s.gateway.ParseAndVerifyWebhook(headers, rawBody)
	if err != nil {
		if errors.Is(err, skypay.ErrInvalidWebhookSignature) {
			if auditErr := s.writePaymentAudit(ctx, nil, "INVALID_WEBHOOK_SIGNATURE", uuid.Nil, ipAddress, map[string]any{
				"error": err.Error(),
			}); auditErr != nil {
				s.logger.Error("failed to audit invalid webhook signature", slog.String("error", auditErr.Error()))
			}
			return domain.NewError(domain.ErrUnauthorized, "INVALID_WEBHOOK_SIGNATURE", "Invalid webhook signature", nil)
		}
		if errors.Is(err, skypay.ErrDuplicateWebhookEvent) {
			return nil
		}
		return domain.NewError(domain.ErrValidation, "INVALID_WEBHOOK_PAYLOAD", err.Error(), nil)
	}

	_, err = s.verifyAndReconcileByReference(ctx, event.PaymentReference, nil, ipAddress)
	return err
}

func (s *PaymentService) verifyAndReconcileByReference(
	ctx context.Context,
	paymentRef string,
	actorID *uuid.UUID,
	ipAddress *string,
) (*dto.PaymentVerifyResponse, error) {
	ref := strings.TrimSpace(paymentRef)
	if ref == "" {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_PAYMENT_REFERENCE", "Payment reference is required", nil)
	}

	// Unlocked lookup to resolve immutable OrderID and EventID for canonical lock ordering.
	payMeta, err := s.paymentRepo.GetByPaymentReference(ctx, ref)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "PAYMENT_NOT_FOUND", "Payment not found", nil)
		}
		return nil, err
	}
	ordMeta, err := s.orderRepo.GetByID(ctx, payMeta.OrderID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
		}
		return nil, err
	}

	// Server-to-server verification outside DB locks (BR-05)
	verResp, err := s.gateway.VerifyPayment(ctx, ref)
	if err != nil {
		if errors.Is(err, skypay.ErrGatewayTimeout) {
			return nil, domain.NewError(domain.ErrGatewayTimeout, "PAYMENT_VERIFY_TIMEOUT", "Payment verification timed out", nil)
		}
		return nil, domain.NewError(domain.ErrBadGateway, "PAYMENT_VERIFY_FAILED", "Unable to verify payment with gateway", nil)
	}

	var result *dto.PaymentVerifyResponse

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		// Canonical lock order: events -> orders -> payments (id ASC) -> reservations -> ticket_categories (id ASC)
		event, eErr := s.eventRepo.GetByIDForUpdate(txCtx, ordMeta.EventID)
		if eErr != nil {
			return eErr
		}
		order, oErr := s.orderRepo.GetByIDForUpdate(txCtx, ordMeta.ID)
		if oErr != nil {
			return oErr
		}
		lockedPayments, lErr := s.paymentRepo.LockByOrderIDForUpdate(txCtx, order.ID)
		if lErr != nil {
			return lErr
		}

		var payment *models.Payment
		for i := range lockedPayments {
			if lockedPayments[i].ID == payMeta.ID || lockedPayments[i].PaymentReference == ref {
				cp := lockedPayments[i]
				payment = &cp
				break
			}
		}
		if payment == nil {
			return domain.NewError(domain.ErrNotFound, "PAYMENT_NOT_FOUND", "Payment not found", nil)
		}

		res, rErr := s.resRepo.GetByIDForUpdate(txCtx, order.ReservationID)
		if rErr != nil {
			return rErr
		}

		orderDec, decErr := dto.ParseDecimalAmount(order.TotalAmount)
		if decErr != nil {
			return decErr
		}

		var provRefPtr *string
		if strings.TrimSpace(verResp.ProviderReference) != "" {
			pr := strings.TrimSpace(verResp.ProviderReference)
			provRefPtr = &pr
		}

		switch verResp.Status {
		case skypay.ProviderStatusPending:
			result = &dto.PaymentVerifyResponse{
				Payment:        dto.ToPaymentDetailResponse(payment),
				OrderStatus:    order.Status,
				TicketsIssued:  0,
				RefundRequired: order.Status == models.OrderStatusRefundRequired,
			}
			return nil

		case skypay.ProviderStatusFailed, skypay.ProviderStatusCancelled:
			targetPayStatus := models.PaymentStatusFailed
			if verResp.Status == skypay.ProviderStatusCancelled {
				targetPayStatus = models.PaymentStatusCancelled
			}
			var reasonPtr *string
			if strings.TrimSpace(verResp.FailureReason) != "" {
				r := strings.TrimSpace(verResp.FailureReason)
				reasonPtr = &r
			}

			if payment.Status != models.PaymentStatusSuccess &&
				order.Status != models.OrderStatusConfirmed &&
				order.Status != models.OrderStatusRefundRequired &&
				order.Status != models.OrderStatusRefunded {
				updatedP, uErr := s.paymentRepo.UpdateVerificationResult(
					txCtx, payment.ID, targetPayStatus, provRefPtr, reasonPtr, verResp.RawPayload, now,
				)
				if uErr != nil {
					return uErr
				}
				payment = updatedP

				if order.Status == models.OrderStatusPending {
					targetOrdStatus := models.OrderStatusFailed
					if targetPayStatus == models.PaymentStatusCancelled {
						targetOrdStatus = models.OrderStatusCancelled
					}
					if err := s.orderRepo.UpdateStatus(txCtx, order.ID, targetOrdStatus); err != nil {
						return err
					}
					order.Status = targetOrdStatus
				}

				if res.Status == models.ReservationStatusActive {
					if relErr := s.releaseActiveReservationLocked(txCtx, res); relErr != nil {
						return relErr
					}
				}

				auditAction := "PAYMENT_FAILED"
				if targetPayStatus == models.PaymentStatusCancelled {
					auditAction = "PAYMENT_CANCELLED"
				}
				if auditErr := s.writePaymentAudit(txCtx, actorID, auditAction, order.ID, ipAddress, map[string]any{
					"payment_id": payment.ID.String(),
					"reason":     verResp.FailureReason,
				}); auditErr != nil {
					return auditErr
				}
			}

			result = &dto.PaymentVerifyResponse{
				Payment:        dto.ToPaymentDetailResponse(payment),
				OrderStatus:    order.Status,
				TicketsIssued:  0,
				RefundRequired: order.Status == models.OrderStatusRefundRequired,
			}
			return nil

		case skypay.ProviderStatusSuccess:
			// Idempotent short-circuit if already confirmed or marked for refund resolution
			if order.Status == models.OrderStatusConfirmed && payment.Status == models.PaymentStatusSuccess {
				result = &dto.PaymentVerifyResponse{
					Payment:        dto.ToPaymentDetailResponse(payment),
					OrderStatus:    order.Status,
					TicketsIssued:  0,
					RefundRequired: false,
				}
				return nil
			}
			if (order.Status == models.OrderStatusRefundRequired || order.Status == models.OrderStatusRefunded) &&
				payment.Status == models.PaymentStatusSuccess {
				result = &dto.PaymentVerifyResponse{
					Payment:        dto.ToPaymentDetailResponse(payment),
					OrderStatus:    order.Status,
					TicketsIssued:  0,
					RefundRequired: order.Status == models.OrderStatusRefundRequired,
				}
				return nil
			}

			// Mandatory amount & currency integrity check against authoritative order
			verCurr := strings.ToUpper(strings.TrimSpace(verResp.Currency))
			if verCurr == "" || verCurr != strings.ToUpper(strings.TrimSpace(order.Currency)) {
				if auditErr := s.writePaymentAudit(txCtx, actorID, "PAYMENT_CURRENCY_MISMATCH", payment.ID, ipAddress, map[string]any{
					"expected": order.Currency,
					"actual":   verCurr,
				}); auditErr != nil {
					return auditErr
				}
				return domain.NewError(domain.ErrConflict, "PAYMENT_CURRENCY_MISMATCH", "Verified payment currency does not match order", nil)
			}
			verDec, vErr := dto.ParseDecimalAmount(verResp.Amount)
			if vErr != nil || verDec.Cents != orderDec.Cents {
				if auditErr := s.writePaymentAudit(txCtx, actorID, "PAYMENT_AMOUNT_MISMATCH", payment.ID, ipAddress, map[string]any{
					"expected_cents": orderDec.Cents,
					"actual_amount":  verResp.Amount,
				}); auditErr != nil {
					return auditErr
				}
				return domain.NewError(domain.ErrConflict, "PAYMENT_AMOUNT_MISMATCH", "Verified payment amount does not match order total", nil)
			}

			updatedP, uErr := s.paymentRepo.UpdateVerificationResult(
				txCtx, payment.ID, models.PaymentStatusSuccess, provRefPtr, nil, verResp.RawPayload, now,
			)
			if uErr != nil {
				return uErr
			}
			payment = updatedP

			// Unexpected late capture after order was already FAILED/CANCELLED -> REFUND_REQUIRED
			if order.Status == models.OrderStatusFailed || order.Status == models.OrderStatusCancelled {
				return s.transitionToRefundRequired(
					txCtx, actorID, event, order, payment, res, ipAddress,
					"ORDER_REFUND_REQUIRED_TERMINAL_ORDER",
					fmt.Sprintf("Payment captured for order %s after it reached %s status. Refund queued.", order.OrderNumber, order.Status),
					map[string]any{
						"reason":       "ORDER_ALREADY_TERMINAL",
						"order_status": order.Status,
						"payment_id":   payment.ID.String(),
					},
					&result,
				)
			}

			// Suspended / non-approved event guard (DEC-28): zero tickets, zero commissions, REFUND_REQUIRED
			if event.Status != models.EventStatusApproved {
				return s.transitionToRefundRequired(
					txCtx, actorID, event, order, payment, res, ipAddress,
					"ORDER_REFUND_REQUIRED",
					fmt.Sprintf("Payment succeeded for order %s, but the event is not active. Our team will process a refund.", order.OrderNumber),
					map[string]any{
						"reason":       "EVENT_NOT_APPROVED",
						"event_status": event.Status,
						"payment_id":   payment.ID.String(),
					},
					&result,
				)
			}

			// Lock ticket_categories in ascending UUID order
			orderItems, err := s.getOrderItems(txCtx, order.ID)
			if err != nil {
				return err
			}
			sort.Slice(orderItems, func(i, j int) bool {
				return orderItems[i].TicketCategoryID.String() < orderItems[j].TicketCategoryID.String()
			})

			catIDs := make([]uuid.UUID, 0, len(orderItems))
			seenCats := make(map[uuid.UUID]struct{}, len(orderItems))
			for _, it := range orderItems {
				if _, ok := seenCats[it.TicketCategoryID]; !ok {
					seenCats[it.TicketCategoryID] = struct{}{}
					catIDs = append(catIDs, it.TicketCategoryID)
				}
			}
			lockedCats, lErr := s.resRepo.LockCategoriesByIDsForUpdate(txCtx, event.ID, catIDs)
			if lErr != nil {
				return lErr
			}
			catByID := make(map[uuid.UUID]models.TicketCategory, len(lockedCats))
			for _, c := range lockedCats {
				catByID[c.ID] = c
			}

			// Normal active hold vs late webhook on expired hold
			if res.Status == models.ReservationStatusActive {
				for _, it := range orderItems {
					if cErr := s.orderRepo.ConvertReservedToSold(txCtx, it.TicketCategoryID, it.Quantity); cErr != nil {
						return cErr
					}
				}
				if err := s.resRepo.UpdateStatus(txCtx, res.ID, models.ReservationStatusConfirmed); err != nil {
					return err
				}
			} else {
				// Late webhook on expired/released hold: pre-check all categories under lock BEFORE mutating any row
				for _, it := range orderItems {
					cat, ok := catByID[it.TicketCategoryID]
					if !ok || cat.AvailableQuantity() < it.Quantity {
						return s.transitionToRefundRequired(
							txCtx, actorID, event, order, payment, res, ipAddress,
							"ORDER_REFUND_REQUIRED_SOLD_OUT",
							fmt.Sprintf("Payment arrived after hold expiry for order %s and tickets are sold out. Refund queued.", order.OrderNumber),
							map[string]any{
								"payment_id": payment.ID.String(),
								"reason":     "EVENT_SOLD_OUT",
							},
							&result,
						)
					}
				}
				for _, it := range orderItems {
					if sErr := s.orderRepo.IncrementSoldFromUnallocated(txCtx, it.TicketCategoryID, it.Quantity); sErr != nil {
						return sErr
					}
				}
				if res.Status == models.ReservationStatusExpired {
					if err := s.resRepo.UpdateStatus(txCtx, res.ID, models.ReservationStatusConfirmed); err != nil {
						return err
					}
				}
			}

			// Resolve commission rule & record immutable commission_records entry
			rule, err := s.commissionRepo.ResolveActiveRule(txCtx, event.ID, event.OrganizerID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					rule, err = s.commissionRepo.EnsureDefaultGlobalRule(txCtx, dto.FormatBasisPointsRate(s.defaultCommissionBps))
					if err != nil {
						return err
					}
				} else {
					return err
				}
			}
			rateBps, err := dto.ParseRateBasisPoints(rule.Rate)
			if err != nil {
				return err
			}
			commCents, netCents, err := dto.ComputeCommissionCents(orderDec.Cents, rateBps)
			if err != nil {
				return err
			}
			if err := s.commissionRepo.CreateRecord(txCtx, &models.CommissionRecord{
				ID:                 uuid.New(),
				OrderID:            order.ID,
				CommissionRuleID:   rule.ID,
				GrossAmount:        dto.DecimalAmount{Cents: orderDec.Cents}.String(),
				Currency:           order.Currency,
				CommissionRate:     dto.FormatBasisPointsRate(rateBps),
				CommissionAmount:   dto.DecimalAmount{Cents: commCents}.String(),
				OrganizerNetAmount: dto.DecimalAmount{Cents: netCents}.String(),
				CreatedAt:          now,
			}); err != nil {
				return err
			}

			// Issue tickets
			ticketsToCreate := make([]models.Ticket, 0)
			for _, it := range orderItems {
				for seq := 1; seq <= it.Quantity; seq++ {
					tktNum, tErr := utils.GenerateTicketNumber()
					if tErr != nil {
						return tErr
					}
					payload, hash, sErr := s.qrSigner.SignTicketQR(tktNum)
					if sErr != nil {
						return sErr
					}
					ticketsToCreate = append(ticketsToCreate, models.Ticket{
						ID:             uuid.New(),
						TicketNumber:   tktNum,
						OrderItemID:    it.ID,
						TicketSequence: seq,
						QRPayload:      payload,
						QRTokenHash:    hash,
						Status:         models.TicketStatusValid,
						IssuedAt:       now,
					})
				}
			}
			if err := s.ticketRepo.CreateBatch(txCtx, ticketsToCreate); err != nil {
				return err
			}

			if err := s.orderRepo.UpdateStatus(txCtx, order.ID, models.OrderStatusConfirmed); err != nil {
				return err
			}
			order.Status = models.OrderStatusConfirmed

			if auditErr := s.writePaymentAudit(txCtx, actorID, "PAYMENT_CONFIRMED", order.ID, ipAddress, map[string]any{
				"payment_id":      payment.ID.String(),
				"tickets_issued":  len(ticketsToCreate),
				"commission_rate": dto.FormatBasisPointsRate(rateBps),
			}); auditErr != nil {
				return auditErr
			}
			if notifErr := s.notifRepo.Create(txCtx, &models.Notification{
				UserID:  order.CustomerID,
				Title:   "Ticket Purchase Confirmed",
				Message: fmt.Sprintf("Your order %s is confirmed and %d electronic ticket(s) have been issued.", order.OrderNumber, len(ticketsToCreate)),
				Type:    models.NotificationTypeTicketPurchaseConfirmed,
			}); notifErr != nil {
				return notifErr
			}

			if s.orgRepo != nil {
				if org, orgErr := s.orgRepo.GetByID(txCtx, event.OrganizerID); orgErr == nil && org != nil {
					if orgNotifErr := s.notifRepo.Create(txCtx, &models.Notification{
						UserID: org.UserID,
						Title:  "New Ticket Sale Confirmed",
						Message: fmt.Sprintf(
							"Order %s (%s %s) for \"%s\" was confirmed with %d ticket(s) issued.",
							order.OrderNumber, order.Currency, order.TotalAmount, event.Name, len(ticketsToCreate),
						),
						Type: models.NotificationTypeNewTicketSale,
					}); orgNotifErr != nil {
						return orgNotifErr
					}
				}
			}

			result = &dto.PaymentVerifyResponse{
				Payment:        dto.ToPaymentDetailResponse(payment),
				OrderStatus:    models.OrderStatusConfirmed,
				TicketsIssued:  len(ticketsToCreate),
				RefundRequired: false,
			}
			return nil

		default:
			return domain.NewError(domain.ErrValidation, "UNSUPPORTED_PAYMENT_STATUS", "Unsupported gateway payment status", nil)
		}
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PaymentService) releaseActiveReservationLocked(txCtx context.Context, res *models.Reservation) error {
	items, err := s.resRepo.ListItemsByReservationID(txCtx, res.ID)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		seen := make(map[uuid.UUID]struct{}, len(items))
		catIDs := make([]uuid.UUID, 0, len(items))
		for _, it := range items {
			if _, ok := seen[it.TicketCategoryID]; !ok {
				seen[it.TicketCategoryID] = struct{}{}
				catIDs = append(catIDs, it.TicketCategoryID)
			}
		}
		if _, err := s.resRepo.LockCategoriesByIDsForUpdate(txCtx, res.EventID, catIDs); err != nil {
			return err
		}
		for _, it := range items {
			if err := s.resRepo.DecrementReservedQuantity(txCtx, it.TicketCategoryID, it.Quantity); err != nil {
				return err
			}
		}
	}
	return s.resRepo.UpdateStatus(txCtx, res.ID, models.ReservationStatusCancelled)
}

func (s *PaymentService) transitionToRefundRequired(
	txCtx context.Context,
	actorID *uuid.UUID,
	event *models.Event,
	order *models.Order,
	payment *models.Payment,
	res *models.Reservation,
	ipAddress *string,
	auditAction string,
	customerMsg string,
	auditDetails map[string]any,
	resultOut **dto.PaymentVerifyResponse,
) error {
	if err := s.orderRepo.UpdateStatus(txCtx, order.ID, models.OrderStatusRefundRequired); err != nil {
		return err
	}
	order.Status = models.OrderStatusRefundRequired

	if res != nil && res.Status == models.ReservationStatusActive {
		if err := s.releaseActiveReservationLocked(txCtx, res); err != nil {
			return err
		}
	}

	if err := s.writePaymentAudit(txCtx, actorID, auditAction, order.ID, ipAddress, auditDetails); err != nil {
		return err
	}

	if err := s.notifRepo.Create(txCtx, &models.Notification{
		UserID:  order.CustomerID,
		Title:   "Refund Required for Order",
		Message: customerMsg,
		Type:    models.NotificationTypeOrderRefundRequired,
	}); err != nil {
		return err
	}

	adminRole := models.RoleAdmin
	activeFlag := true
	admins, _, err := s.userRepo.List(txCtx, repositories.UserListFilter{
		Role:     &adminRole,
		IsActive: &activeFlag,
		Page:     1,
		Limit:    100,
	})
	if err == nil {
		for _, adm := range admins {
			if admErr := s.notifRepo.Create(txCtx, &models.Notification{
				UserID: adm.ID,
				Title:  "Order Requires Manual Refund",
				Message: fmt.Sprintf(
					"Order %s (%s %s) for event \"%s\" received payment %s and requires manual refund resolution.",
					order.OrderNumber, order.Currency, order.TotalAmount, event.Name, payment.PaymentReference,
				),
				Type: models.NotificationTypeOrderRefundRequired,
			}); admErr != nil {
				return admErr
			}
		}
	}

	*resultOut = &dto.PaymentVerifyResponse{
		Payment:        dto.ToPaymentDetailResponse(payment),
		OrderStatus:    models.OrderStatusRefundRequired,
		TicketsIssued:  0,
		RefundRequired: true,
	}
	return nil
}

func (s *PaymentService) getOrderItems(ctx context.Context, orderID uuid.UUID) ([]models.OrderItem, error) {
	detail, err := s.orderRepo.GetDetailByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	return detail.Items, nil
}

func (s *PaymentService) markInitiationUnknown(ctx context.Context, paymentID uuid.UUID, ipAddress *string, reason string) error {
	return s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if _, err := s.paymentRepo.UpdateInitiationResult(txCtx, paymentID, models.PaymentStatusInitiationUnknown, nil, nil); err != nil {
			return err
		}
		return s.writePaymentAudit(txCtx, nil, "PAYMENT_INITIATION_UNKNOWN", paymentID, ipAddress, map[string]any{
			"reason": reason,
		})
	})
}

func (s *PaymentService) applyFailedPaymentTX3(ctx context.Context, paymentID uuid.UUID, reason string, rawPayload any, ipAddress *string) error {
	payMeta, err := s.paymentRepo.GetByID(ctx, paymentID)
	if err != nil {
		return err
	}
	ordMeta, err := s.orderRepo.GetByID(ctx, payMeta.OrderID)
	if err != nil {
		return err
	}

	return s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		// Canonical lock order: events -> orders -> payments (id ASC) -> reservations -> ticket_categories (id ASC)
		if _, err := s.eventRepo.GetByIDForUpdate(txCtx, ordMeta.EventID); err != nil {
			return err
		}
		order, err := s.orderRepo.GetByIDForUpdate(txCtx, ordMeta.ID)
		if err != nil {
			return err
		}
		lockedPayments, err := s.paymentRepo.LockByOrderIDForUpdate(txCtx, order.ID)
		if err != nil {
			return err
		}
		var p *models.Payment
		for i := range lockedPayments {
			if lockedPayments[i].ID == paymentID {
				cp := lockedPayments[i]
				p = &cp
				break
			}
		}
		if p == nil {
			return domain.ErrNotFound
		}

		res, err := s.resRepo.GetByIDForUpdate(txCtx, order.ReservationID)
		if err != nil {
			return err
		}

		if p.Status == models.PaymentStatusSuccess ||
			order.Status == models.OrderStatusConfirmed ||
			order.Status == models.OrderStatusRefundRequired ||
			order.Status == models.OrderStatusRefunded {
			return nil
		}

		rCopy := reason
		if _, err := s.paymentRepo.UpdateVerificationResult(txCtx, p.ID, models.PaymentStatusFailed, nil, &rCopy, rawPayload, now); err != nil {
			return err
		}
		if order.Status == models.OrderStatusPending {
			if err := s.orderRepo.UpdateStatus(txCtx, order.ID, models.OrderStatusFailed); err != nil {
				return err
			}
		}
		if res.Status == models.ReservationStatusActive {
			if err := s.releaseActiveReservationLocked(txCtx, res); err != nil {
				return err
			}
		}
		return s.writePaymentAudit(txCtx, nil, "PAYMENT_FAILED", order.ID, ipAddress, map[string]any{
			"payment_id": paymentID.String(),
			"reason":     reason,
		})
	})
}

func (s *PaymentService) writePaymentAudit(ctx context.Context, userID *uuid.UUID, action string, entityID uuid.UUID, ipAddress *string, details map[string]any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("marshal payment audit details: %w", err)
	}
	var eidPtr *uuid.UUID
	if entityID != uuid.Nil {
		eid := entityID
		eidPtr = &eid
	}
	return s.auditRepo.Create(ctx, &models.AuditLog{
		UserID:     userID,
		Action:     action,
		EntityType: "payment",
		EntityID:   eidPtr,
		Details:    b,
		IPAddress:  ipAddress,
	})
}

func extractCheckoutURL(raw *json.RawMessage) string {
	if raw == nil || len(*raw) == 0 {
		return ""
	}
	var body struct {
		CheckoutURL string `json:"checkout_url"`
	}
	if err := json.Unmarshal(*raw, &body); err != nil {
		return ""
	}
	return strings.TrimSpace(body.CheckoutURL)
}

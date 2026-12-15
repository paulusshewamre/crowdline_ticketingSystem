package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type OrderService struct {
	txManager       repositories.TransactionManager
	userRepo        repositories.UserRepository
	eventRepo       repositories.EventRepository
	resRepo         repositories.ReservationRepository
	orderRepo       repositories.OrderRepository
	ticketRepo      repositories.TicketRepository
	notifRepo       repositories.NotificationRepository
	auditRepo       repositories.AuditLogRepository
	defaultCurrency string
	logger          *slog.Logger
	now             func() time.Time
}

func NewOrderService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	eventRepo repositories.EventRepository,
	resRepo repositories.ReservationRepository,
	orderRepo repositories.OrderRepository,
	ticketRepo repositories.TicketRepository,
	notifRepo repositories.NotificationRepository,
	auditRepo repositories.AuditLogRepository,
	defaultCurrency string,
) (*OrderService, error) {
	if txManager == nil || userRepo == nil || eventRepo == nil || resRepo == nil ||
		orderRepo == nil || ticketRepo == nil || notifRepo == nil || auditRepo == nil {
		return nil, fmt.Errorf("all OrderService dependencies are required")
	}
	curr := strings.ToUpper(strings.TrimSpace(defaultCurrency))
	if curr == "" {
		curr = "ETB"
	}
	return &OrderService{
		txManager:       txManager,
		userRepo:        userRepo,
		eventRepo:       eventRepo,
		resRepo:         resRepo,
		orderRepo:       orderRepo,
		ticketRepo:      ticketRepo,
		notifRepo:       notifRepo,
		auditRepo:       auditRepo,
		defaultCurrency: curr,
		logger:          slog.Default(),
		now:             time.Now,
	}, nil
}

func (s *OrderService) SetLogger(l *slog.Logger) {
	if l != nil {
		s.logger = l
	}
}

func (s *OrderService) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

// CheckoutReservation atomically converts an active unexpired reservation hold into a PENDING order.
// Canonical lock order: users -> events -> orders -> reservations.
func (s *OrderService) CheckoutReservation(
	ctx context.Context,
	customerID uuid.UUID,
	reservationID uuid.UUID,
	ipAddress *string,
) (*dto.OrderResponse, error) {
	if customerID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if reservationID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_RESERVATION_ID", "Invalid reservation ID", nil)
	}

	var out *dto.OrderResponse

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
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
			return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "Only customer accounts can checkout reservations", nil)
		}

		resDetail, err := s.resRepo.GetDetailByID(txCtx, reservationID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "RESERVATION_NOT_FOUND", "Reservation not found", nil)
			}
			return err
		}

		if resDetail.CustomerID != customerID {
			return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not own this reservation", nil)
		}

		// Lock event first (canonical order: users -> events -> orders -> reservations)
		event, err := s.eventRepo.GetByIDForUpdate(txCtx, resDetail.EventID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "EVENT_NOT_FOUND", "Event not found", nil)
			}
			return err
		}

		if event.Status == models.EventStatusSuspended {
			return domain.NewError(domain.ErrConflict, "EVENT_SUSPENDED", "Event is suspended and cannot proceed to checkout", nil)
		}
		if event.Status != models.EventStatusApproved {
			return domain.NewError(domain.ErrConflict, "EVENT_NOT_PURCHASABLE", "Event is not available for checkout", nil)
		}
		if !event.StartDate.After(now) {
			return domain.NewError(domain.ErrConflict, "EVENT_NOT_PURCHASABLE", "Event has already started", nil)
		}

		// Check if an order already exists for this reservation (lock existing order row if present)
		if existingOrder, ordErr := s.orderRepo.GetByReservationIDForUpdate(txCtx, reservationID); ordErr == nil {
			return domain.NewError(
				domain.ErrConflict,
				"RESERVATION_ALREADY_CHECKED_OUT",
				"An order has already been created for this reservation",
				map[string]any{
					"order_id":     existingOrder.ID.String(),
					"order_status": existingOrder.Status,
				},
			)
		} else if !errors.Is(ordErr, domain.ErrNotFound) {
			return ordErr
		}

		// Lock reservation row and verify ACTIVE & unexpired
		lockedRes, err := s.resRepo.GetByIDForUpdate(txCtx, reservationID)
		if err != nil {
			return err
		}
		if lockedRes.Status != models.ReservationStatusActive {
			return domain.NewError(
				domain.ErrConflict,
				"INVALID_STATE_TRANSITION",
				fmt.Sprintf("Reservation in %s status cannot be checked out", lockedRes.Status),
				nil,
			)
		}
		if !lockedRes.ExpiresAt.After(now) {
			return domain.NewError(
				domain.ErrConflict,
				"RESERVATION_EXPIRED",
				"Reservation hold has expired",
				nil,
			)
		}

		items, err := s.resRepo.ListItemsByReservationID(txCtx, reservationID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return domain.NewError(domain.ErrValidation, "EMPTY_RESERVATION", "Reservation has no items", nil)
		}

		var totalCents int64
		orderID := uuid.New()
		orderItems := make([]models.OrderItem, 0, len(items))

		for _, it := range items {
			if it.Quantity <= 0 {
				return fmt.Errorf("invalid reservation item quantity")
			}
			unitDec, pErr := dto.ParseDecimalAmount(it.UnitPrice)
			if pErr != nil {
				return fmt.Errorf("parse unit price: %w", pErr)
			}
			qty := int64(it.Quantity)
			if unitDec.Cents > 0 && qty > math.MaxInt64/unitDec.Cents {
				return fmt.Errorf("line total overflow")
			}
			lineCents := unitDec.Cents * qty
			if lineCents > dto.MaxNumeric12_2Cents || totalCents > dto.MaxNumeric12_2Cents-lineCents {
				return fmt.Errorf("order amount exceeds NUMERIC(12,2)")
			}
			totalCents += lineCents

			orderItems = append(orderItems, models.OrderItem{
				ID:               uuid.New(),
				OrderID:          orderID,
				TicketCategoryID: it.TicketCategoryID,
				Quantity:         it.Quantity,
				UnitPrice:        unitDec.String(),
				LineTotal:        dto.DecimalAmount{Cents: lineCents}.String(),
			})
		}

		orderNum, err := utils.GenerateOrderNumber(now)
		if err != nil {
			return err
		}

		order := &models.Order{
			ID:            orderID,
			OrderNumber:   orderNum,
			CustomerID:    customerID,
			EventID:       event.ID,
			ReservationID: reservationID,
			TotalAmount:   dto.DecimalAmount{Cents: totalCents}.String(),
			Currency:      s.defaultCurrency,
			Status:        models.OrderStatusPending,
			CreatedAt:     now,
			UpdatedAt:     now,
		}

		if err := s.orderRepo.CreateWithItems(txCtx, order, orderItems); err != nil {
			return err
		}

		auditBytes, _ := json.Marshal(map[string]any{
			"order_number":   order.OrderNumber,
			"reservation_id": reservationID.String(),
			"event_id":       event.ID.String(),
			"total_amount":   order.TotalAmount,
			"currency":       order.Currency,
		})
		eid := order.ID
		uid := customerID
		if err := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &uid,
			Action:     "ORDER_CREATED",
			EntityType: "order",
			EntityID:   &eid,
			Details:    auditBytes,
			IPAddress:  ipAddress,
		}); err != nil {
			return err
		}

		resp := dto.ToOrderResponse(order, orderItems, nil, nil)
		out = &resp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *OrderService) GetOrder(ctx context.Context, actorID uuid.UUID, actorRole models.UserRole, orderID uuid.UUID) (*dto.OrderResponse, error) {
	if actorID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if orderID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_ORDER_ID", "Invalid order ID", nil)
	}

	detail, err := s.orderRepo.GetDetailByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
		}
		return nil, err
	}

	if actorRole != models.RoleAdmin && detail.Order.CustomerID != actorID {
		return nil, domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not have permission to view this order", nil)
	}

	resp := dto.ToOrderResponse(&detail.Order, detail.Items, detail.Payments, detail.CommissionRecord)
	return &resp, nil
}

func (s *OrderService) ListMyOrders(ctx context.Context, customerID uuid.UUID, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error) {
	if customerID == uuid.Nil {
		return nil, 0, 0, 0, domain.ErrUnauthorized
	}
	filter, page, limit, err := buildOrderListFilter(q)
	if err != nil {
		return nil, 0, 0, 0, err
	}

	orders, total, err := s.orderRepo.ListByCustomerID(ctx, customerID, filter)
	if err != nil {
		return nil, 0, 0, 0, err
	}

	out := make([]dto.OrderResponse, 0, len(orders))
	for i := range orders {
		out = append(out, dto.ToOrderResponse(&orders[i], nil, nil, nil))
	}
	return out, total, page, limit, nil
}

func (s *OrderService) ListAdminOrders(ctx context.Context, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error) {
	filter, page, limit, err := buildOrderListFilter(q)
	if err != nil {
		return nil, 0, 0, 0, err
	}

	orders, total, err := s.orderRepo.ListAdmin(ctx, filter)
	if err != nil {
		return nil, 0, 0, 0, err
	}

	out := make([]dto.OrderResponse, 0, len(orders))
	for i := range orders {
		out = append(out, dto.ToOrderResponse(&orders[i], nil, nil, nil))
	}
	return out, total, page, limit, nil
}

// ResolveManualRefund transitions a REFUND_REQUIRED order to REFUNDED and cancels any linked tickets.
// Canonical lock order: users (admin) -> orders -> tickets (id ASC).
func (s *OrderService) ResolveManualRefund(
	ctx context.Context,
	adminID uuid.UUID,
	orderID uuid.UUID,
	req dto.ResolveRefundRequest,
	ipAddress *string,
) (*dto.OrderResponse, error) {
	if adminID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if orderID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_ORDER_ID", "Invalid order ID", nil)
	}
	notes := strings.TrimSpace(req.ResolutionNotes)
	if len(notes) < 3 {
		return nil, domain.NewError(domain.ErrValidation, "VALIDATION_ERROR", "Resolution notes are required", nil)
	}

	var out *dto.OrderResponse

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		adminUser, err := s.userRepo.GetByIDForUpdate(txCtx, adminID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.ErrUnauthorized
			}
			return err
		}
		if !adminUser.IsActive || adminUser.Role != models.RoleAdmin {
			return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "Admin privileges required", nil)
		}

		order, err := s.orderRepo.GetByIDForUpdate(txCtx, orderID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "ORDER_NOT_FOUND", "Order not found", nil)
			}
			return err
		}

		if order.Status != models.OrderStatusRefundRequired {
			return domain.NewError(
				domain.ErrConflict,
				"INVALID_STATE_TRANSITION",
				fmt.Sprintf("Order in %s status cannot be resolved as refunded", order.Status),
				nil,
			)
		}

		if _, err := s.ticketRepo.LockByOrderIDForUpdate(txCtx, orderID); err != nil {
			return err
		}
		cancelledCount, err := s.ticketRepo.CancelByOrderID(txCtx, orderID)
		if err != nil {
			return err
		}

		if err := s.orderRepo.UpdateStatus(txCtx, orderID, models.OrderStatusRefunded); err != nil {
			return err
		}
		order.Status = models.OrderStatusRefunded
		order.UpdatedAt = now

		auditBytes, _ := json.Marshal(map[string]any{
			"order_number":      order.OrderNumber,
			"resolution_notes":  notes,
			"external_ref":      req.ExternalRefundRef,
			"cancelled_tickets": cancelledCount,
		})
		eid := order.ID
		uid := adminID
		if err := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &uid,
			Action:     "ORDER_REFUND_RESOLVED",
			EntityType: "order",
			EntityID:   &eid,
			Details:    auditBytes,
			IPAddress:  ipAddress,
		}); err != nil {
			return err
		}

		if err := s.notifRepo.Create(txCtx, &models.Notification{
			UserID:  order.CustomerID,
			Title:   "Order Refund Processed",
			Message: fmt.Sprintf("Your refund for order %s (%s %s) has been recorded as completed.", order.OrderNumber, order.Currency, order.TotalAmount),
			Type:    models.NotificationTypeOrderRefunded,
		}); err != nil {
			return err
		}

		detail, err := s.orderRepo.GetDetailByID(txCtx, orderID)
		if err != nil {
			return err
		}
		resp := dto.ToOrderResponse(&detail.Order, detail.Items, detail.Payments, detail.CommissionRecord)
		out = &resp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func buildOrderListFilter(q dto.OrderListQuery) (repositories.OrderListFilter, int, int, error) {
	page := q.Page
	if page < 1 {
		page = 1
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}

	var statusPtr *models.OrderStatus
	if strings.TrimSpace(q.Status) != "" {
		st := models.OrderStatus(strings.ToUpper(strings.TrimSpace(q.Status)))
		switch st {
		case models.OrderStatusPending,
			models.OrderStatusConfirmed,
			models.OrderStatusFailed,
			models.OrderStatusCancelled,
			models.OrderStatusExpired,
			models.OrderStatusRefundRequired,
			models.OrderStatusRefunded:
			statusPtr = &st
		default:
			return repositories.OrderListFilter{}, 0, 0, domain.NewError(
				domain.ErrValidation,
				"INVALID_ORDER_STATUS",
				"Invalid order status filter",
				nil,
			)
		}
	}

	var eventIDPtr *uuid.UUID
	if strings.TrimSpace(q.EventID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(q.EventID))
		if err != nil || parsed == uuid.Nil {
			return repositories.OrderListFilter{}, 0, 0, domain.NewError(
				domain.ErrValidation,
				"INVALID_EVENT_ID",
				"Invalid event_id filter",
				nil,
			)
		}
		eventIDPtr = &parsed
	}

	return repositories.OrderListFilter{
		Status:  statusPtr,
		EventID: eventIDPtr,
		Page:    page,
		Limit:   limit,
	}, page, limit, nil
}

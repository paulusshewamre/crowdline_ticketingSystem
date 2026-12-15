package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

// ReservationService implements customer ticket hold creation, inspection, and cancellation (FR-08, FR-09).
type ReservationService struct {
	txManager       repositories.TransactionManager
	userRepo        repositories.UserRepository
	eventRepo       repositories.EventRepository
	resRepo         repositories.ReservationRepository
	auditRepo       repositories.AuditLogRepository
	reservationTTL  time.Duration
	defaultCurrency string
	logger          *slog.Logger
	now             func() time.Time
}

// NewReservationService constructs a ReservationService after validating all required dependencies.
func NewReservationService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	eventRepo repositories.EventRepository,
	resRepo repositories.ReservationRepository,
	auditRepo repositories.AuditLogRepository,
	reservationTTL time.Duration,
	defaultCurrency string,
) (*ReservationService, error) {
	if txManager == nil {
		return nil, fmt.Errorf("txManager cannot be nil")
	}
	if userRepo == nil {
		return nil, fmt.Errorf("userRepo cannot be nil")
	}
	if eventRepo == nil {
		return nil, fmt.Errorf("eventRepo cannot be nil")
	}
	if resRepo == nil {
		return nil, fmt.Errorf("resRepo cannot be nil")
	}
	if auditRepo == nil {
		return nil, fmt.Errorf("auditRepo cannot be nil")
	}
	if reservationTTL <= 0 {
		return nil, fmt.Errorf("reservationTTL must be greater than zero")
	}

	currency := strings.ToUpper(strings.TrimSpace(defaultCurrency))
	if currency == "" {
		currency = "ETB"
	}
	if len(currency) != 3 {
		return nil, fmt.Errorf("defaultCurrency must be a 3-letter ISO code, got %q", defaultCurrency)
	}

	return &ReservationService{
		txManager:       txManager,
		userRepo:        userRepo,
		eventRepo:       eventRepo,
		resRepo:         resRepo,
		auditRepo:       auditRepo,
		reservationTTL:  reservationTTL,
		defaultCurrency: currency,
		logger:          slog.Default(),
		now:             time.Now,
	}, nil
}

// SetLogger overrides the structured logger used by the service.
func (s *ReservationService) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

// SetClock overrides the time source (primarily for deterministic testing).
func (s *ReservationService) SetClock(nowFn func() time.Time) {
	if nowFn != nil {
		s.now = nowFn
	}
}

type normalizedReservationItem struct {
	categoryID uuid.UUID
	quantity   int
}

// CreateReservation atomically creates a temporary ACTIVE ticket hold for an active CUSTOMER (FR-08, FR-09, BR-02).
func (s *ReservationService) CreateReservation(
	ctx context.Context,
	customerID uuid.UUID,
	req dto.CreateReservationRequest,
	ipAddress *string,
) (*dto.ReservationResponse, error) {
	if customerID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}

	eventID, err := uuid.Parse(strings.TrimSpace(req.EventID))
	if err != nil || eventID == uuid.Nil {
		return nil, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Invalid event ID",
			map[string]string{"field": "event_id"},
		)
	}

	if len(req.Items) == 0 || len(req.Items) > 20 {
		return nil, domain.NewError(
			domain.ErrValidation,
			"VALIDATION_ERROR",
			"Reservation must include between 1 and 20 ticket categories",
			map[string]string{"field": "items"},
		)
	}

	seenCategories := make(map[uuid.UUID]struct{}, len(req.Items))
	normalizedItems := make([]normalizedReservationItem, 0, len(req.Items))
	for _, rawItem := range req.Items {
		catID, parseErr := uuid.Parse(strings.TrimSpace(rawItem.TicketCategoryID))
		if parseErr != nil || catID == uuid.Nil {
			return nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_CATEGORY_ID",
				"Invalid ticket category ID",
				map[string]string{"field": "ticket_category_id"},
			)
		}
		if _, exists := seenCategories[catID]; exists {
			return nil, domain.NewError(
				domain.ErrConflict,
				"DUPLICATE_RESERVATION_CATEGORY",
				"Duplicate ticket category in reservation",
				map[string]string{"ticket_category_id": catID.String()},
			)
		}
		if rawItem.Quantity <= 0 || rawItem.Quantity > 1000000 {
			return nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_RESERVATION_QUANTITY",
				"Ticket quantity must be between 1 and 1,000,000",
				map[string]string{"field": "quantity"},
			)
		}
		seenCategories[catID] = struct{}{}
		normalizedItems = append(normalizedItems, normalizedReservationItem{
			categoryID: catID,
			quantity:   rawItem.Quantity,
		})
	}

	// Sort items in ascending UUID order so row locks and inventory updates are strictly deterministic.
	sort.Slice(normalizedItems, func(i, j int) bool {
		return normalizedItems[i].categoryID.String() < normalizedItems[j].categoryID.String()
	})

	sortedCategoryIDs := make([]uuid.UUID, len(normalizedItems))
	for i, item := range normalizedItems {
		sortedCategoryIDs[i] = item.categoryID
	}

	var response *dto.ReservationResponse

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		// 1. Lock and verify customer row inside the transaction (eliminates TOCTOU race with admin deactivation).
		if custErr := s.ensureActiveCustomerLocked(txCtx, customerID); custErr != nil {
			return custErr
		}

		// 2. Canonical lock order: parent events row first (blocks concurrent AdminSuspendEvent).
		event, evErr := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if evErr != nil {
			if errors.Is(evErr, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "EVENT_NOT_FOUND", "Event not found", nil)
			}
			return evErr
		}

		if event.Status == models.EventStatusSuspended {
			return domain.NewError(
				domain.ErrConflict,
				"EVENT_SUSPENDED",
				"Event is currently suspended and cannot accept reservations",
				nil,
			)
		}
		if event.Status != models.EventStatusApproved {
			return domain.NewError(domain.ErrNotFound, "EVENT_NOT_FOUND", "Event not found", nil)
		}
		if !event.StartDate.After(now) {
			return domain.NewError(
				domain.ErrConflict,
				"EVENT_NOT_PURCHASABLE",
				"Ticket sales are closed because the event has already started",
				nil,
			)
		}

		// 3. Canonical lock order: ticket_categories in ascending UUID order.
		lockedCategories, lockErr := s.resRepo.LockCategoriesByIDsForUpdate(txCtx, eventID, sortedCategoryIDs)
		if lockErr != nil {
			return lockErr
		}
		if len(lockedCategories) != len(normalizedItems) {
			return domain.NewError(
				domain.ErrNotFound,
				"TICKET_CATEGORY_NOT_FOUND",
				"One or more selected ticket categories were not found for this event",
				nil,
			)
		}

		catByID := make(map[uuid.UUID]models.TicketCategory, len(lockedCategories))
		catNameMap := make(map[uuid.UUID]string, len(lockedCategories))
		for _, cat := range lockedCategories {
			catByID[cat.ID] = cat
			catNameMap[cat.ID] = cat.Name
		}

		resID := uuid.New()
		resItems := make([]models.ReservationItem, 0, len(normalizedItems))
		currency := s.defaultCurrency

		for _, reqItem := range normalizedItems {
			cat := catByID[reqItem.categoryID]

			catCurrency := strings.ToUpper(strings.TrimSpace(cat.Currency))
			if catCurrency == "" {
				catCurrency = s.defaultCurrency
			}
			if catCurrency != currency {
				return domain.NewError(
					domain.ErrConflict,
					"CURRENCY_MISMATCH",
					fmt.Sprintf("Ticket category %q uses currency %s, expected %s", cat.Name, catCurrency, currency),
					map[string]string{
						"ticket_category_id": cat.ID.String(),
						"expected_currency":  currency,
						"actual_currency":    catCurrency,
					},
				)
			}

			if !cat.IsActive {
				return domain.NewError(
					domain.ErrConflict,
					"CATEGORY_INACTIVE",
					fmt.Sprintf("Ticket category %q is not active", cat.Name),
					map[string]string{"ticket_category_id": cat.ID.String()},
				)
			}

			available := cat.TotalQuantity - cat.SoldQuantity - cat.ReservedQuantity
			if available < reqItem.quantity {
				return domain.NewError(
					domain.ErrInsufficientInventory,
					"INSUFFICIENT_INVENTORY",
					fmt.Sprintf("Insufficient available tickets for %q", cat.Name),
					map[string]any{
						"ticket_category_id": cat.ID.String(),
						"requested":          reqItem.quantity,
						"available":          maxInt(0, available),
					},
				)
			}

			unitDec, priceErr := dto.ParseDecimalAmount(cat.Price)
			if priceErr != nil {
				return fmt.Errorf("parse category %s price: %w", cat.ID, priceErr)
			}

			if incErr := s.resRepo.IncrementReservedQuantity(txCtx, cat.ID, reqItem.quantity); incErr != nil {
				return incErr
			}

			resItems = append(resItems, models.ReservationItem{
				ID:               uuid.New(),
				ReservationID:    resID,
				TicketCategoryID: cat.ID,
				Quantity:         reqItem.quantity,
				UnitPrice:        unitDec.String(),
			})
		}

		reservation := &models.Reservation{
			ID:         resID,
			CustomerID: customerID,
			EventID:    eventID,
			Status:     models.ReservationStatusActive,
			ExpiresAt:  now.Add(s.reservationTTL),
			CreatedAt:  now,
			UpdatedAt:  now,
		}

		if createErr := s.resRepo.CreateWithItems(txCtx, reservation, resItems); createErr != nil {
			return createErr
		}

		resp, dtoErr := dto.ToReservationResponse(reservation, event, catNameMap, currency, now)
		if dtoErr != nil {
			return dtoErr
		}

		if auditErr := s.writeReservationAudit(txCtx, customerID, "RESERVATION_CREATED", reservation.ID, ipAddress, map[string]any{
			"event_id":     eventID.String(),
			"expires_at":   reservation.ExpiresAt.Format(time.RFC3339),
			"total_amount": resp.TotalAmount,
			"currency":     resp.Currency,
			"item_count":   len(resItems),
		}); auditErr != nil {
			return auditErr
		}

		response = resp
		return nil
	})
	if err != nil {
		return nil, err
	}

	return response, nil
}

// GetReservation returns an ownership-verified reservation hold for the authenticated CUSTOMER (FR-09, BR-08).
// Note: GET remains side-effect-free (DEC-30); IsExpired indicates whether ExpiresAt <= now while Status reflects DB state.
func (s *ReservationService) GetReservation(
	ctx context.Context,
	customerID uuid.UUID,
	reservationID uuid.UUID,
) (*dto.ReservationResponse, error) {
	if customerID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if reservationID == uuid.Nil {
		return nil, domain.NewError(
			domain.ErrValidation,
			"INVALID_RESERVATION_ID",
			"Reservation ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	if err := s.ensureActiveCustomerRead(ctx, customerID); err != nil {
		return nil, err
	}

	detail, err := s.resRepo.GetDetailByID(ctx, reservationID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "RESERVATION_NOT_FOUND", "Reservation not found", nil)
		}
		return nil, err
	}

	if detail.CustomerID != customerID {
		return nil, domain.NewError(
			domain.ErrForbidden,
			"FORBIDDEN",
			"You do not have permission to access this reservation",
			nil,
		)
	}

	catNames := make(map[uuid.UUID]string, len(detail.Items))
	currency := s.defaultCurrency
	currencyResolved := false
	for _, item := range detail.Items {
		if item.TicketCategory != nil {
			catNames[item.TicketCategoryID] = item.TicketCategory.Name
			if !currencyResolved && strings.TrimSpace(item.TicketCategory.Currency) != "" {
				currency = strings.ToUpper(strings.TrimSpace(item.TicketCategory.Currency))
				currencyResolved = true
			}
		}
	}

	return dto.ToReservationResponse(detail, detail.Event, catNames, currency, s.now().UTC())
}

// CancelReservation cancels a customer's ACTIVE unexpired reservation and atomically releases held inventory (FR-09).
func (s *ReservationService) CancelReservation(
	ctx context.Context,
	customerID uuid.UUID,
	reservationID uuid.UUID,
	ipAddress *string,
) error {
	if customerID == uuid.Nil {
		return domain.ErrUnauthorized
	}
	if reservationID == uuid.Nil {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_RESERVATION_ID",
			"Reservation ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	return s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		// 1. Lock and verify customer inside the transaction (closes TOCTOU with admin deactivation).
		if custErr := s.ensureActiveCustomerLocked(txCtx, customerID); custErr != nil {
			return custErr
		}

		// 2. Canonical lock order: orders -> reservations -> ticket_categories ASC.
		blocked, ordErr := s.resRepo.LockAndCheckBlockingOrderForReservation(txCtx, reservationID)
		if ordErr != nil {
			return ordErr
		}
		if blocked {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Reservation has a linked order and cannot be cancelled directly",
				nil,
			)
		}

		// 3. Lock reservation row and verify ownership, status, and expiration.
		res, resErr := s.resRepo.GetByIDForUpdate(txCtx, reservationID)
		if resErr != nil {
			if errors.Is(resErr, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "RESERVATION_NOT_FOUND", "Reservation not found", nil)
			}
			return resErr
		}

		if res.CustomerID != customerID {
			return domain.NewError(
				domain.ErrForbidden,
				"FORBIDDEN",
				"You do not have permission to cancel this reservation",
				nil,
			)
		}

		if res.Status != models.ReservationStatusActive {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				fmt.Sprintf("Reservation in %s status cannot be cancelled", res.Status),
				nil,
			)
		}

		if !res.ExpiresAt.After(now) {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"RESERVATION_EXPIRED",
				"Reservation has already expired",
				nil,
			)
		}

		// 4. Load reservation items ordered by ticket_category_id ASC and verify all categories exist and are locked.
		items, itemsErr := s.resRepo.ListItemsByReservationID(txCtx, reservationID)
		if itemsErr != nil {
			return itemsErr
		}
		if len(items) == 0 {
			return fmt.Errorf("inventory accounting inconsistency: reservation %s has no items", reservationID)
		}

		seenCatIDs := make(map[uuid.UUID]struct{}, len(items))
		catIDs := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			if _, exists := seenCatIDs[item.TicketCategoryID]; !exists {
				seenCatIDs[item.TicketCategoryID] = struct{}{}
				catIDs = append(catIDs, item.TicketCategoryID)
			}
		}

		lockedCats, lockErr := s.resRepo.LockCategoriesByIDsForUpdate(txCtx, res.EventID, catIDs)
		if lockErr != nil {
			return lockErr
		}
		if len(lockedCats) != len(catIDs) {
			return fmt.Errorf(
				"inventory accounting inconsistency: locked %d of %d categories for reservation %s",
				len(lockedCats),
				len(catIDs),
				reservationID,
			)
		}

		for _, item := range items {
			if decErr := s.resRepo.DecrementReservedQuantity(txCtx, item.TicketCategoryID, item.Quantity); decErr != nil {
				return decErr
			}
		}

		if updErr := s.resRepo.UpdateStatus(txCtx, reservationID, models.ReservationStatusCancelled); updErr != nil {
			return updErr
		}

		return s.writeReservationAudit(txCtx, customerID, "RESERVATION_CANCELLED", reservationID, ipAddress, map[string]any{
			"event_id": res.EventID.String(),
		})
	})
}

func (s *ReservationService) ensureActiveCustomerLocked(txCtx context.Context, customerID uuid.UUID) error {
	user, err := s.userRepo.GetByIDForUpdate(txCtx, customerID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return err
	}
	return validateCustomerUser(user)
}

func (s *ReservationService) ensureActiveCustomerRead(ctx context.Context, customerID uuid.UUID) error {
	user, err := s.userRepo.GetByID(ctx, customerID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return err
	}
	return validateCustomerUser(user)
}

func validateCustomerUser(user *models.User) error {
	if !user.IsActive {
		return domain.NewError(
			domain.ErrForbidden,
			"ACCOUNT_DEACTIVATED",
			"Your account has been deactivated",
			nil,
		)
	}
	if user.Role != models.RoleCustomer {
		return domain.NewError(
			domain.ErrForbidden,
			"FORBIDDEN",
			"Only customer accounts can manage ticket reservations",
			nil,
		)
	}
	return nil
}

func (s *ReservationService) writeReservationAudit(
	ctx context.Context,
	userID uuid.UUID,
	action string,
	entityID uuid.UUID,
	ipAddress *string,
	details map[string]any,
) error {
	payload, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("marshal reservation audit details: %w", err)
	}
	uid := userID
	eid := entityID
	return s.auditRepo.Create(ctx, &models.AuditLog{
		UserID:     &uid,
		Action:     action,
		EntityType: "reservation",
		EntityID:   &eid,
		Details:    payload,
		IPAddress:  ipAddress,
	})
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

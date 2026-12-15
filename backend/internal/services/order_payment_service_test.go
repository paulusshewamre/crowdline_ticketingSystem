package services

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/skypay"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type memPhase7Store struct {
	mu           sync.Mutex
	users        map[uuid.UUID]*models.User
	organizers   map[uuid.UUID]*models.OrganizerProfile
	events       map[uuid.UUID]*models.Event
	categories   map[uuid.UUID]*models.TicketCategory
	reservations map[uuid.UUID]*models.Reservation
	resItems     map[uuid.UUID][]models.ReservationItem
	orders       map[uuid.UUID]*models.Order
	orderItems   map[uuid.UUID][]models.OrderItem
	payments     map[uuid.UUID]*models.Payment
	tickets      map[uuid.UUID]*models.Ticket
	commRules    map[uuid.UUID]*models.CommissionRule
	commRecords  map[uuid.UUID]*models.CommissionRecord
	notifs       []models.Notification
	audits       []models.AuditLog
}

func newMemPhase7Store() *memPhase7Store {
	return &memPhase7Store{
		users:        make(map[uuid.UUID]*models.User),
		organizers:   make(map[uuid.UUID]*models.OrganizerProfile),
		events:       make(map[uuid.UUID]*models.Event),
		categories:   make(map[uuid.UUID]*models.TicketCategory),
		reservations: make(map[uuid.UUID]*models.Reservation),
		resItems:     make(map[uuid.UUID][]models.ReservationItem),
		orders:       make(map[uuid.UUID]*models.Order),
		orderItems:   make(map[uuid.UUID][]models.OrderItem),
		payments:     make(map[uuid.UUID]*models.Payment),
		tickets:      make(map[uuid.UUID]*models.Ticket),
		commRules:    make(map[uuid.UUID]*models.CommissionRule),
		commRecords:  make(map[uuid.UUID]*models.CommissionRecord),
	}
}

type memPhase7TxManager struct{}

func (memPhase7TxManager) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type memP7UserRepo struct{ s *memPhase7Store }

func (r *memP7UserRepo) Create(_ context.Context, u *models.User) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	cp := *u
	r.s.users[u.ID] = &cp
	return nil
}
func (r *memP7UserRepo) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	u, ok := r.s.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (r *memP7UserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return r.GetByID(ctx, id)
}
func (r *memP7UserRepo) GetByEmail(_ context.Context, _ string) (*models.User, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7UserRepo) UpdateProfile(_ context.Context, _ uuid.UUID, _ string, _ *string) (*models.User, error) {
	return nil, nil
}
func (r *memP7UserRepo) UpdatePasswordAndBumpTokenVersion(_ context.Context, _ uuid.UUID, _ string) (*models.User, error) {
	return nil, nil
}
func (r *memP7UserRepo) UpdateStatus(_ context.Context, _ uuid.UUID, _ bool, _ bool) (*models.User, error) {
	return nil, nil
}
func (r *memP7UserRepo) List(_ context.Context, filter repositories.UserListFilter) ([]models.User, int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var out []models.User
	for _, u := range r.s.users {
		if filter.Role != nil && u.Role != *filter.Role {
			continue
		}
		if filter.IsActive != nil && u.IsActive != *filter.IsActive {
			continue
		}
		out = append(out, *u)
	}
	return out, int64(len(out)), nil
}

type memP7OrgRepo struct{ s *memPhase7Store }

func (r *memP7OrgRepo) CreateProfile(_ context.Context, _ *models.OrganizerProfile) error {
	return nil
}
func (r *memP7OrgRepo) GetByUserID(_ context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, o := range r.s.organizers {
		if o.UserID == userID {
			cp := *o
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *memP7OrgRepo) GetByUserIDForUpdate(ctx context.Context, uid uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByUserID(ctx, uid)
}
func (r *memP7OrgRepo) GetByID(_ context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	o, ok := r.s.organizers[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *o
	return &cp, nil
}
func (r *memP7OrgRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByID(ctx, id)
}
func (r *memP7OrgRepo) GetAdminDetailByID(_ context.Context, _ uuid.UUID) (*repositories.OrganizerListRecord, error) {
	return nil, nil
}
func (r *memP7OrgRepo) UpdateProfile(_ context.Context, _ *models.OrganizerProfile) (*models.OrganizerProfile, error) {
	return nil, nil
}
func (r *memP7OrgRepo) UpdateApprovalStatus(_ context.Context, _ uuid.UUID, _ models.ApprovalStatus, _ *string, _ uuid.UUID, _ time.Time) (*models.OrganizerProfile, error) {
	return nil, nil
}
func (r *memP7OrgRepo) List(_ context.Context, _ repositories.OrganizerListFilter) ([]repositories.OrganizerListRecord, int64, error) {
	return nil, 0, nil
}

type memP7EventRepo struct{ s *memPhase7Store }

func (r *memP7EventRepo) Create(_ context.Context, _ *models.Event) error { return nil }
func (r *memP7EventRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Event, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	ev, ok := r.s.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *ev
	return &cp, nil
}
func (r *memP7EventRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Event, error) {
	return r.GetByID(ctx, id)
}
func (r *memP7EventRepo) GetByIDAndOrganizerID(_ context.Context, _, _ uuid.UUID) (*models.Event, error) {
	return nil, nil
}
func (r *memP7EventRepo) GetByIDAndOrganizerIDForUpdate(_ context.Context, _, _ uuid.UUID) (*models.Event, error) {
	return nil, nil
}
func (r *memP7EventRepo) Update(_ context.Context, _ *models.Event) (*models.Event, error) {
	return nil, nil
}
func (r *memP7EventRepo) ListPublic(_ context.Context, _ repositories.PublicEventListFilter) ([]repositories.PublicEventRecord, int64, error) {
	return nil, 0, nil
}
func (r *memP7EventRepo) GetPublicDetailByID(_ context.Context, _ uuid.UUID) (*repositories.PublicEventRecord, error) {
	return nil, nil
}
func (r *memP7EventRepo) ListByOrganizerID(_ context.Context, _ uuid.UUID, _ repositories.OrganizerEventListFilter) ([]repositories.OrganizerEventListRecord, int64, error) {
	return nil, 0, nil
}
func (r *memP7EventRepo) ListAdmin(_ context.Context, _ repositories.AdminEventListFilter) ([]repositories.AdminEventListRecord, int64, error) {
	return nil, 0, nil
}
func (r *memP7EventRepo) GetAdminDetailByID(_ context.Context, _ uuid.UUID) (*repositories.AdminEventListRecord, error) {
	return nil, nil
}
func (r *memP7EventRepo) UpdateReviewDecision(_ context.Context, _ uuid.UUID, _ models.EventStatus, _ *string, _ uuid.UUID, _ time.Time, _ *time.Time) (*models.Event, error) {
	return nil, nil
}
func (r *memP7EventRepo) SuspendCascade(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ string) (*repositories.SuspensionCascadeResult, error) {
	return nil, nil
}
func (r *memP7EventRepo) UnsuspendCascade(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ *string) (*repositories.UnsuspensionCascadeResult, error) {
	return nil, nil
}

type memP7ResRepo struct{ s *memPhase7Store }

func (r *memP7ResRepo) CreateWithItems(_ context.Context, res *models.Reservation, items []models.ReservationItem) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	cp := *res
	r.s.reservations[res.ID] = &cp
	r.s.resItems[res.ID] = append([]models.ReservationItem(nil), items...)
	return nil
}
func (r *memP7ResRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Reservation, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	res, ok := r.s.reservations[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *res
	return &cp, nil
}
func (r *memP7ResRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Reservation, error) {
	return r.GetByID(ctx, id)
}
func (r *memP7ResRepo) GetDetailByID(_ context.Context, id uuid.UUID) (*models.Reservation, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	res, ok := r.s.reservations[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *res
	cp.Items = append([]models.ReservationItem(nil), r.s.resItems[id]...)
	return &cp, nil
}
func (r *memP7ResRepo) ListItemsByReservationID(_ context.Context, id uuid.UUID) ([]models.ReservationItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	return append([]models.ReservationItem(nil), r.s.resItems[id]...), nil
}
func (r *memP7ResRepo) UpdateStatus(_ context.Context, id uuid.UUID, st models.ReservationStatus) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	res, ok := r.s.reservations[id]
	if !ok {
		return domain.ErrNotFound
	}
	res.Status = st
	return nil
}
func (r *memP7ResRepo) LockCategoriesByIDsForUpdate(_ context.Context, eventID uuid.UUID, ids []uuid.UUID) ([]models.TicketCategory, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := make([]models.TicketCategory, 0, len(ids))
	for _, id := range ids {
		if c, ok := r.s.categories[id]; ok && c.EventID == eventID {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out, nil
}
func (r *memP7ResRepo) IncrementReservedQuantity(_ context.Context, catID uuid.UUID, delta int) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	c := r.s.categories[catID]
	c.ReservedQuantity += delta
	return nil
}
func (r *memP7ResRepo) DecrementReservedQuantity(_ context.Context, catID uuid.UUID, delta int) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	c := r.s.categories[catID]
	if c.ReservedQuantity < delta {
		return domain.ErrConflict
	}
	c.ReservedQuantity -= delta
	return nil
}
func (r *memP7ResRepo) LockAndCheckBlockingOrderForReservation(_ context.Context, _ uuid.UUID) (bool, error) {
	return false, nil
}
func (r *memP7ResRepo) ExpireOverdueBatch(_ context.Context, _ time.Time, _ int) (int64, error) {
	return 0, nil
}

type memP7OrderRepo struct{ s *memPhase7Store }

func (r *memP7OrderRepo) CreateWithItems(_ context.Context, order *models.Order, items []models.OrderItem) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, existing := range r.s.orders {
		if existing.ReservationID == order.ReservationID {
			return domain.NewError(domain.ErrConflict, "RESERVATION_ALREADY_CHECKED_OUT", "duplicate", nil)
		}
	}
	cp := *order
	r.s.orders[order.ID] = &cp
	r.s.orderItems[order.ID] = append([]models.OrderItem(nil), items...)
	return nil
}
func (r *memP7OrderRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Order, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	o, ok := r.s.orders[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *o
	return &cp, nil
}
func (r *memP7OrderRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	return r.GetByID(ctx, id)
}
func (r *memP7OrderRepo) GetByReservationIDForUpdate(_ context.Context, resID uuid.UUID) (*models.Order, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, o := range r.s.orders {
		if o.ReservationID == resID {
			cp := *o
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *memP7OrderRepo) GetDetailByID(_ context.Context, id uuid.UUID) (*repositories.OrderDetailRecord, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	o, ok := r.s.orders[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	items := append([]models.OrderItem(nil), r.s.orderItems[id]...)
	for i := range items {
		if c, ok := r.s.categories[items[i].TicketCategoryID]; ok {
			catCopy := *c
			items[i].TicketCategory = &catCopy
		}
	}
	var pays []models.Payment
	for _, p := range r.s.payments {
		if p.OrderID == id {
			pays = append(pays, *p)
		}
	}
	var comm *models.CommissionRecord
	if cr, ok := r.s.commRecords[id]; ok {
		cp := *cr
		comm = &cp
	}
	return &repositories.OrderDetailRecord{
		Order:            *o,
		Items:            items,
		Payments:         pays,
		CommissionRecord: comm,
	}, nil
}
func (r *memP7OrderRepo) ListByCustomerID(_ context.Context, customerID uuid.UUID, filter repositories.OrderListFilter) ([]models.Order, int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var out []models.Order
	for _, o := range r.s.orders {
		if o.CustomerID != customerID {
			continue
		}
		if filter.Status != nil && o.Status != *filter.Status {
			continue
		}
		out = append(out, *o)
	}
	return out, int64(len(out)), nil
}
func (r *memP7OrderRepo) ListAdmin(_ context.Context, filter repositories.OrderListFilter) ([]models.Order, int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var out []models.Order
	for _, o := range r.s.orders {
		if filter.Status != nil && o.Status != *filter.Status {
			continue
		}
		out = append(out, *o)
	}
	return out, int64(len(out)), nil
}
func (r *memP7OrderRepo) UpdateStatus(_ context.Context, id uuid.UUID, status models.OrderStatus) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	o, ok := r.s.orders[id]
	if !ok {
		return domain.ErrNotFound
	}
	o.Status = status
	return nil
}
func (r *memP7OrderRepo) ConvertReservedToSold(_ context.Context, catID uuid.UUID, qty int) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	c := r.s.categories[catID]
	if c.ReservedQuantity < qty || c.SoldQuantity+c.ReservedQuantity > c.TotalQuantity {
		return domain.NewError(domain.ErrConflict, "INSUFFICIENT_RESERVED_INVENTORY", "insufficient reserved", nil)
	}
	c.ReservedQuantity -= qty
	c.SoldQuantity += qty
	return nil
}
func (r *memP7OrderRepo) IncrementSoldFromUnallocated(_ context.Context, catID uuid.UUID, qty int) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	c := r.s.categories[catID]
	if c.SoldQuantity+c.ReservedQuantity+qty > c.TotalQuantity {
		return domain.NewError(domain.ErrConflict, "EVENT_SOLD_OUT", "sold out", nil)
	}
	c.SoldQuantity += qty
	return nil
}

type memP7PaymentRepo struct{ s *memPhase7Store }

func (r *memP7PaymentRepo) Create(_ context.Context, p *models.Payment) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	cp := *p
	r.s.payments[p.ID] = &cp
	return nil
}
func (r *memP7PaymentRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	p, ok := r.s.payments[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *p
	return &cp, nil
}
func (r *memP7PaymentRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	return r.GetByID(ctx, id)
}
func (r *memP7PaymentRepo) GetByPaymentReference(_ context.Context, ref string) (*models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, p := range r.s.payments {
		if p.PaymentReference == ref {
			cp := *p
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *memP7PaymentRepo) GetByPaymentReferenceForUpdate(ctx context.Context, ref string) (*models.Payment, error) {
	return r.GetByPaymentReference(ctx, ref)
}
func (r *memP7PaymentRepo) LockByOrderIDForUpdate(_ context.Context, orderID uuid.UUID) ([]models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var out []models.Payment
	for _, p := range r.s.payments {
		if p.OrderID == orderID {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out, nil
}
func (r *memP7PaymentRepo) GetInFlightByOrderIDForUpdate(_ context.Context, orderID uuid.UUID) (*models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, p := range r.s.payments {
		if p.OrderID == orderID && (p.Status == models.PaymentStatusInitiating || p.Status == models.PaymentStatusPending || p.Status == models.PaymentStatusInitiationUnknown) {
			cp := *p
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *memP7PaymentRepo) GetByOrderIDAndIdempotencyKey(_ context.Context, orderID uuid.UUID, key string) (*models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, p := range r.s.payments {
		if p.OrderID == orderID && p.IdempotencyKey == key {
			cp := *p
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *memP7PaymentRepo) ListByOrderID(_ context.Context, orderID uuid.UUID) ([]models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var out []models.Payment
	for _, p := range r.s.payments {
		if p.OrderID == orderID {
			out = append(out, *p)
		}
	}
	return out, nil
}
func (r *memP7PaymentRepo) UpdateInitiationResult(_ context.Context, id uuid.UUID, st models.PaymentStatus, provRef *string, rawPayload any) (*models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	p, ok := r.s.payments[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	p.Status = st
	if provRef != nil {
		pr := *provRef
		p.ProviderReference = &pr
	}
	if rawPayload != nil {
		if rawPtr, ok := rawPayload.(*jsonRawMessageAlias); ok {
			_ = rawPtr
		}
	}
	cp := *p
	return &cp, nil
}
func (r *memP7PaymentRepo) UpdateVerificationResult(_ context.Context, id uuid.UUID, st models.PaymentStatus, provRef *string, reason *string, _ any, verifiedAt time.Time) (*models.Payment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	p, ok := r.s.payments[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	p.Status = st
	if provRef != nil && *provRef != "" {
		pr := *provRef
		p.ProviderReference = &pr
	}
	p.FailureReason = reason
	vt := verifiedAt.UTC()
	p.VerifiedAt = &vt
	cp := *p
	return &cp, nil
}

type jsonRawMessageAlias = []byte

type memP7TicketRepo struct{ s *memPhase7Store }

func (r *memP7TicketRepo) CreateBatch(_ context.Context, tickets []models.Ticket) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for i := range tickets {
		cp := tickets[i]
		r.s.tickets[cp.ID] = &cp
	}
	return nil
}
func (r *memP7TicketRepo) ListByCustomerID(_ context.Context, _ uuid.UUID, _ repositories.TicketListFilter) ([]repositories.TicketSummaryRecord, int64, error) {
	return nil, 0, nil
}
func (r *memP7TicketRepo) GetDetailByIDAndCustomerID(_ context.Context, _, _ uuid.UUID) (*repositories.TicketSummaryRecord, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7TicketRepo) GetSummaryByID(_ context.Context, _ uuid.UUID) (*repositories.TicketSummaryRecord, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7TicketRepo) GetByQRTokenHashForUpdate(_ context.Context, _ string) (*models.Ticket, uuid.UUID, error) {
	return nil, uuid.Nil, domain.ErrNotFound
}
func (r *memP7TicketRepo) GetByTicketNumberForUpdate(_ context.Context, _ string) (*models.Ticket, uuid.UUID, error) {
	return nil, uuid.Nil, domain.ErrNotFound
}
func (r *memP7TicketRepo) MarkUsedIfValid(_ context.Context, _ uuid.UUID, _ time.Time) (bool, error) {
	return false, nil
}
func (r *memP7TicketRepo) LockByOrderIDForUpdate(_ context.Context, orderID uuid.UUID) ([]models.Ticket, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	itemIDs := make(map[uuid.UUID]struct{})
	for _, it := range r.s.orderItems[orderID] {
		itemIDs[it.ID] = struct{}{}
	}
	var out []models.Ticket
	for _, t := range r.s.tickets {
		if _, ok := itemIDs[t.OrderItemID]; ok {
			out = append(out, *t)
		}
	}
	return out, nil
}
func (r *memP7TicketRepo) CancelByOrderID(_ context.Context, orderID uuid.UUID) (int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	itemIDs := make(map[uuid.UUID]struct{})
	for _, it := range r.s.orderItems[orderID] {
		itemIDs[it.ID] = struct{}{}
	}
	var cnt int64
	for _, t := range r.s.tickets {
		if _, ok := itemIDs[t.OrderItemID]; ok && (t.Status == models.TicketStatusValid || t.Status == models.TicketStatusSuspended) {
			t.Status = models.TicketStatusCancelled
			cnt++
		}
	}
	return cnt, nil
}

type memP7CommissionRepo struct{ s *memPhase7Store }

func (r *memP7CommissionRepo) EnsureDefaultGlobalRule(_ context.Context, defaultRate string) (*models.CommissionRule, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, cr := range r.s.commRules {
		if cr.ScopeType == models.CommissionScopeGlobal && cr.IsActive {
			cp := *cr
			return &cp, nil
		}
	}
	rule := &models.CommissionRule{
		ID:        uuid.New(),
		ScopeType: models.CommissionScopeGlobal,
		Rate:      defaultRate,
		IsActive:  true,
	}
	r.s.commRules[rule.ID] = rule
	cp := *rule
	return &cp, nil
}
func (r *memP7CommissionRepo) ResolveActiveRule(_ context.Context, eventID, organizerID uuid.UUID) (*models.CommissionRule, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, cr := range r.s.commRules {
		if cr.IsActive && cr.ScopeType == models.CommissionScopeEvent && cr.EventID != nil && *cr.EventID == eventID {
			cp := *cr
			return &cp, nil
		}
	}
	for _, cr := range r.s.commRules {
		if cr.IsActive && cr.ScopeType == models.CommissionScopeOrganizer && cr.OrganizerID != nil && *cr.OrganizerID == organizerID {
			cp := *cr
			return &cp, nil
		}
	}
	for _, cr := range r.s.commRules {
		if cr.IsActive && cr.ScopeType == models.CommissionScopeGlobal {
			cp := *cr
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (r *memP7CommissionRepo) CreateRecord(_ context.Context, rec *models.CommissionRecord) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, exists := r.s.commRecords[rec.OrderID]; exists {
		return domain.NewError(domain.ErrConflict, "COMMISSION_ALREADY_RECORDED", "duplicate", nil)
	}
	cp := *rec
	r.s.commRecords[rec.OrderID] = &cp
	return nil
}
func (r *memP7CommissionRepo) GetByOrderID(_ context.Context, orderID uuid.UUID) (*models.CommissionRecord, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	cr, ok := r.s.commRecords[orderID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *cr
	return &cp, nil
}

type memP7NotifRepo struct{ s *memPhase7Store }

func (r *memP7NotifRepo) Create(_ context.Context, n *models.Notification) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.notifs = append(r.s.notifs, *n)
	return nil
}
func (r *memP7NotifRepo) ListByUserID(_ context.Context, _ uuid.UUID, _ repositories.NotificationListFilter) ([]models.Notification, int64, error) {
	return nil, 0, nil
}
func (r *memP7NotifRepo) CountUnreadByUserID(_ context.Context, _ uuid.UUID) (int64, error) {
	return 0, nil
}
func (r *memP7NotifRepo) GetByIDAndUserID(_ context.Context, _, _ uuid.UUID) (*models.Notification, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7NotifRepo) MarkReadByID(_ context.Context, _, _ uuid.UUID) (*models.Notification, error) {
	return nil, domain.ErrNotFound
}

type memP7AuditRepo struct{ s *memPhase7Store }

func (r *memP7AuditRepo) Create(_ context.Context, a *models.AuditLog) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.audits = append(r.s.audits, *a)
	return nil
}

func setupPhase7Services(t *testing.T) (*memPhase7Store, *OrderService, *PaymentService, *skypay.MockSkyPayGateway, *utils.QRSigner) {
	t.Helper()
	store := newMemPhase7Store()
	txMgr := memPhase7TxManager{}
	userRepo := &memP7UserRepo{s: store}
	orgRepo := &memP7OrgRepo{s: store}
	evRepo := &memP7EventRepo{s: store}
	resRepo := &memP7ResRepo{s: store}
	ordRepo := &memP7OrderRepo{s: store}
	payRepo := &memP7PaymentRepo{s: store}
	tktRepo := &memP7TicketRepo{s: store}
	commRepo := &memP7CommissionRepo{s: store}
	notifRepo := &memP7NotifRepo{s: store}
	auditRepo := &memP7AuditRepo{s: store}

	gw, err := skypay.NewMockSkyPayGateway("test-callback-secret", "http://localhost:4200/customer/checkout")
	require.NoError(t, err)
	signer, err := utils.NewQRSigner("v1:test-qr-secret-0123456789abcdef")
	require.NoError(t, err)

	orderSvc, err := NewOrderService(txMgr, userRepo, evRepo, resRepo, ordRepo, tktRepo, notifRepo, auditRepo, "ETB")
	require.NoError(t, err)

	paySvc, err := NewPaymentService(
		txMgr, userRepo, orgRepo, evRepo, resRepo, ordRepo, payRepo, tktRepo, commRepo, notifRepo, auditRepo, gw, signer,
		PaymentServiceConfig{
			DefaultCommissionRate: "5.00",
			DefaultCurrency:       "ETB",
			CallbackURL:           "http://localhost:8080/api/v1/payments/skypay/callback",
			ReturnBaseURL:         "http://localhost:4200/customer/checkout",
		},
	)
	require.NoError(t, err)
	return store, orderSvc, paySvc, gw, signer
}

func seedPhase7ActiveHold(store *memPhase7Store, now time.Time) (custID, adminID, orgUserID, orgID, evID, catID, resID uuid.UUID) {
	custID = uuid.New()
	adminID = uuid.New()
	orgUserID = uuid.New()
	orgID = uuid.New()
	evID = uuid.New()
	catID = uuid.New()
	resID = uuid.New()

	store.users[custID] = &models.User{ID: custID, Role: models.RoleCustomer, IsActive: true}
	store.users[adminID] = &models.User{ID: adminID, Role: models.RoleAdmin, IsActive: true}
	store.users[orgUserID] = &models.User{ID: orgUserID, Role: models.RoleOrganizer, IsActive: true}
	store.organizers[orgID] = &models.OrganizerProfile{ID: orgID, UserID: orgUserID, ApprovalStatus: models.ApprovalStatusApproved}
	store.events[evID] = &models.Event{
		ID:          evID,
		OrganizerID: orgID,
		Name:        "Addis Tech Conf",
		StartDate:   now.Add(48 * time.Hour),
		Location:    "Millennium Hall",
		Capacity:    100,
		Status:      models.EventStatusApproved,
	}
	store.categories[catID] = &models.TicketCategory{
		ID:               catID,
		EventID:          evID,
		Name:             "VIP",
		Price:            "500.00",
		Currency:         "ETB",
		TotalQuantity:    10,
		SoldQuantity:     0,
		ReservedQuantity: 2,
		IsActive:         true,
	}
	store.reservations[resID] = &models.Reservation{
		ID:         resID,
		CustomerID: custID,
		EventID:    evID,
		Status:     models.ReservationStatusActive,
		ExpiresAt:  now.Add(10 * time.Minute),
	}
	store.resItems[resID] = []models.ReservationItem{
		{
			ID:               uuid.New(),
			ReservationID:    resID,
			TicketCategoryID: catID,
			Quantity:         2,
			UnitPrice:        "500.00",
		},
	}
	return
}

func TestOrderAndPaymentLifecycle_SuccessAndIdempotency(t *testing.T) {
	store, orderSvc, paySvc, gw, signer := setupPhase7Services(t)
	now := time.Now().UTC()
	custID, _, _, _, _, catID, resID := seedPhase7ActiveHold(store, now)

	ord, err := orderSvc.CheckoutReservation(context.Background(), custID, resID, nil)
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusPending, ord.Status)
	require.Equal(t, "1000.00", ord.TotalAmount)
	require.Equal(t, "ETB", ord.Currency)

	// Duplicate checkout rejected with 409 RESERVATION_ALREADY_CHECKED_OUT
	_, err = orderSvc.CheckoutReservation(context.Background(), custID, resID, nil)
	var domErr *domain.Error
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "RESERVATION_ALREADY_CHECKED_OUT", domErr.Code)

	initResp, err := paySvc.InitiatePayment(context.Background(), custID, dto.InitiatePaymentRequest{
		OrderID:        ord.ID.String(),
		IdempotencyKey: "idem-key-00000001",
	}, nil)
	require.NoError(t, err)
	require.Equal(t, models.PaymentStatusPending, initResp.Payment.Status)
	require.NotEmpty(t, initResp.CheckoutURL)

	// Another in-flight key blocked
	_, err = paySvc.InitiatePayment(context.Background(), custID, dto.InitiatePaymentRequest{
		OrderID:        ord.ID.String(),
		IdempotencyKey: "idem-key-00000002",
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "PAYMENT_ALREADY_IN_PROGRESS", domErr.Code)

	// Complete at SkyPay & verify
	gw.SetSessionOutcome(initResp.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
	verResp, err := paySvc.VerifyPayment(context.Background(), custID, models.RoleCustomer, initResp.Payment.ID, nil)
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusConfirmed, verResp.OrderStatus)
	require.Equal(t, 2, verResp.TicketsIssued)
	require.False(t, verResp.RefundRequired)

	// Stock & commission & tickets invariants
	require.Equal(t, 0, store.categories[catID].ReservedQuantity)
	require.Equal(t, 2, store.categories[catID].SoldQuantity)
	require.Equal(t, models.ReservationStatusConfirmed, store.reservations[resID].Status)
	require.Len(t, store.tickets, 2)
	for _, tk := range store.tickets {
		num, ok := signer.VerifyTicketQR(tk.QRPayload)
		require.True(t, ok)
		require.Equal(t, tk.TicketNumber, num)
	}
	cr := store.commRecords[ord.ID]
	require.NotNil(t, cr)
	require.Equal(t, "50.00", cr.CommissionAmount)
	require.Equal(t, "950.00", cr.OrganizerNetAmount)

	// Idempotent re-verify issues zero extra tickets
	ver2, err := paySvc.VerifyPayment(context.Background(), custID, models.RoleCustomer, initResp.Payment.ID, nil)
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusConfirmed, ver2.OrderStatus)
	require.Equal(t, 0, ver2.TicketsIssued)
	require.Len(t, store.tickets, 2)
}

func TestPaymentTimeoutRejectionAndCallbackGuards(t *testing.T) {
	t.Run("TimeoutInitiationUnknownAndRecovery", func(t *testing.T) {
		store, orderSvc, paySvc, gw, _ := setupPhase7Services(t)
		now := time.Now().UTC()
		custID, _, _, _, _, catID, resID := seedPhase7ActiveHold(store, now)

		ord, err := orderSvc.CheckoutReservation(context.Background(), custID, resID, nil)
		require.NoError(t, err)

		gw.SetSimulateTimeout(true)
		_, err = paySvc.InitiatePayment(context.Background(), custID, dto.InitiatePaymentRequest{
			OrderID:        ord.ID.String(),
			IdempotencyKey: "idem-timeout-001",
		}, nil)
		var domErr *domain.Error
		require.ErrorAs(t, err, &domErr)
		require.ErrorIs(t, err, domain.ErrGatewayTimeout)
		require.Equal(t, "PAYMENT_INITIATION_UNKNOWN", domErr.Code)

		// Hold must remain intact
		require.Equal(t, 2, store.categories[catID].ReservedQuantity)
		require.Equal(t, models.ReservationStatusActive, store.reservations[resID].Status)
	})

	t.Run("GatewayRejectionReleasesReservedInventoryTX3", func(t *testing.T) {
		store, orderSvc, paySvc, gw, _ := setupPhase7Services(t)
		now := time.Now().UTC()
		custID, _, _, _, _, catID, resID := seedPhase7ActiveHold(store, now)

		ord, err := orderSvc.CheckoutReservation(context.Background(), custID, resID, nil)
		require.NoError(t, err)

		gw.SetSimulateRejection(true)
		_, err = paySvc.InitiatePayment(context.Background(), custID, dto.InitiatePaymentRequest{
			OrderID:        ord.ID.String(),
			IdempotencyKey: "idem-reject-0001",
		}, nil)
		require.ErrorIs(t, err, domain.ErrBadGateway)
		require.Equal(t, 0, store.categories[catID].ReservedQuantity)
		require.Equal(t, models.OrderStatusFailed, store.orders[ord.ID].Status)
		require.Equal(t, models.ReservationStatusCancelled, store.reservations[resID].Status)
	})

	t.Run("SuspendedEventSuccessTriggersRefundRequiredAndManualResolve", func(t *testing.T) {
		store, orderSvc, paySvc, gw, _ := setupPhase7Services(t)
		now := time.Now().UTC()
		custID, adminID, _, _, evID, catID, resID := seedPhase7ActiveHold(store, now)

		ord, err := orderSvc.CheckoutReservation(context.Background(), custID, resID, nil)
		require.NoError(t, err)
		initResp, err := paySvc.InitiatePayment(context.Background(), custID, dto.InitiatePaymentRequest{
			OrderID:        ord.ID.String(),
			IdempotencyKey: "idem-suspend-001",
		}, nil)
		require.NoError(t, err)

		// Event suspended before payment callback arrives
		store.events[evID].Status = models.EventStatusSuspended
		gw.SetSessionOutcome(initResp.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")

		verResp, err := paySvc.VerifyPayment(context.Background(), custID, models.RoleCustomer, initResp.Payment.ID, nil)
		require.NoError(t, err)
		require.True(t, verResp.RefundRequired)
		require.Equal(t, models.OrderStatusRefundRequired, verResp.OrderStatus)
		require.Equal(t, 0, verResp.TicketsIssued)
		require.Empty(t, store.tickets)
		require.Empty(t, store.commRecords)
		require.Equal(t, 0, store.categories[catID].ReservedQuantity)

		// Admin resolves manual refund
		resolved, err := orderSvc.ResolveManualRefund(context.Background(), adminID, ord.ID, dto.ResolveRefundRequest{
			ResolutionNotes: "Refunded via SkyPay merchant portal",
		}, nil)
		require.NoError(t, err)
		require.Equal(t, models.OrderStatusRefunded, resolved.Status)
	})

	t.Run("LateSuccessAfterExpiryFulfilledOrRefundRequired", func(t *testing.T) {
		store, orderSvc, paySvc, gw, _ := setupPhase7Services(t)
		now := time.Now().UTC()
		custID, _, _, _, _, catID, resID := seedPhase7ActiveHold(store, now)

		ord, err := orderSvc.CheckoutReservation(context.Background(), custID, resID, nil)
		require.NoError(t, err)
		initResp, err := paySvc.InitiatePayment(context.Background(), custID, dto.InitiatePaymentRequest{
			OrderID:        ord.ID.String(),
			IdempotencyKey: "idem-late-000001",
		}, nil)
		require.NoError(t, err)

		// Simulate sweeper expiring hold & releasing reserved_quantity, and another buyer taking all stock
		store.reservations[resID].Status = models.ReservationStatusExpired
		store.orders[ord.ID].Status = models.OrderStatusExpired
		store.categories[catID].ReservedQuantity = 0
		store.categories[catID].SoldQuantity = 9 // Only 1 left, order wants 2

		gw.SetSessionOutcome(initResp.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
		verResp, err := paySvc.VerifyPayment(context.Background(), custID, models.RoleCustomer, initResp.Payment.ID, nil)
		require.NoError(t, err)
		require.True(t, verResp.RefundRequired)
		require.Equal(t, models.OrderStatusRefundRequired, verResp.OrderStatus)
		require.Equal(t, 9, store.categories[catID].SoldQuantity)
		require.Empty(t, store.tickets)
	})

	t.Run("InvalidWebhookSignatureRejected401", func(t *testing.T) {
		_, _, paySvc, _, _ := setupPhase7Services(t)
		err := paySvc.HandleSkyPayCallback(context.Background(), http.Header{}, []byte(`{}`), nil)
		require.ErrorIs(t, err, domain.ErrUnauthorized)
	})
}

func (r *memP7CommissionRepo) ListRules(_ context.Context, _ repositories.CommissionRuleListFilter) ([]repositories.CommissionRuleRecord, int64, error) {
	return nil, 0, nil
}
func (r *memP7CommissionRepo) GetRuleByID(_ context.Context, _ uuid.UUID) (*repositories.CommissionRuleRecord, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7CommissionRepo) GetRuleByIDForUpdate(_ context.Context, _ uuid.UUID) (*models.CommissionRule, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7CommissionRepo) LockRuleTarget(_ context.Context, _ models.CommissionScopeType, _, _ *uuid.UUID) error {
	return nil
}
func (r *memP7CommissionRepo) LockActiveRuleForTarget(_ context.Context, _ models.CommissionScopeType, _, _ *uuid.UUID) (*models.CommissionRule, error) {
	return nil, nil
}
func (r *memP7CommissionRepo) DeactivateRule(_ context.Context, _ uuid.UUID) error { return nil }
func (r *memP7CommissionRepo) ActivateRule(_ context.Context, _ uuid.UUID) error   { return nil }
func (r *memP7CommissionRepo) CreateRule(_ context.Context, rule *models.CommissionRule) (*models.CommissionRule, error) {
	return rule, nil
}
func (r *memP7CommissionRepo) UpdateRuleRate(_ context.Context, _ uuid.UUID, _ string) (*models.CommissionRule, error) {
	return nil, domain.ErrNotFound
}
func (r *memP7CommissionRepo) CountActiveGlobalRules(_ context.Context) (int64, error) { return 1, nil }

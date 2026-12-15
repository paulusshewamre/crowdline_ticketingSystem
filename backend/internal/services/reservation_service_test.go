package services

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

// rollbackMemStore serializes transactions and rolls back mutations on error
// so unit tests verify true atomic rollback semantics across multi-step workflows.
type rollbackMemStore struct {
	mu               sync.Mutex
	users            map[uuid.UUID]*models.User
	events           map[uuid.UUID]*models.Event
	categories       map[uuid.UUID]*models.TicketCategory
	reservations     map[uuid.UUID]*models.Reservation
	items            map[uuid.UUID][]models.ReservationItem
	blockingOrder    map[uuid.UUID]bool
	auditEntries     []*models.AuditLog
	lastLockedCatIDs []uuid.UUID
}

type storeSnapshot struct {
	categories   map[uuid.UUID]models.TicketCategory
	reservations map[uuid.UUID]models.Reservation
	items        map[uuid.UUID][]models.ReservationItem
	auditLen     int
}

func (s *rollbackMemStore) takeSnapshotLocked() storeSnapshot {
	cats := make(map[uuid.UUID]models.TicketCategory, len(s.categories))
	for k, v := range s.categories {
		cats[k] = *v
	}
	res := make(map[uuid.UUID]models.Reservation, len(s.reservations))
	for k, v := range s.reservations {
		res[k] = *v
	}
	its := make(map[uuid.UUID][]models.ReservationItem, len(s.items))
	for k, v := range s.items {
		cp := make([]models.ReservationItem, len(v))
		copy(cp, v)
		its[k] = cp
	}
	return storeSnapshot{
		categories:   cats,
		reservations: res,
		items:        its,
		auditLen:     len(s.auditEntries),
	}
}

func (s *rollbackMemStore) restoreSnapshotLocked(snap storeSnapshot) {
	s.categories = make(map[uuid.UUID]*models.TicketCategory, len(snap.categories))
	for k, v := range snap.categories {
		cp := v
		s.categories[k] = &cp
	}
	s.reservations = make(map[uuid.UUID]*models.Reservation, len(snap.reservations))
	for k, v := range snap.reservations {
		cp := v
		s.reservations[k] = &cp
	}
	s.items = make(map[uuid.UUID][]models.ReservationItem, len(snap.items))
	for k, v := range snap.items {
		cp := make([]models.ReservationItem, len(v))
		copy(cp, v)
		s.items[k] = cp
	}
	s.auditEntries = s.auditEntries[:snap.auditLen]
}

func (s *rollbackMemStore) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := s.takeSnapshotLocked()
	if err := fn(ctx); err != nil {
		s.restoreSnapshotLocked(snap)
		return err
	}
	return nil
}

type resTestUserRepo struct {
	store *rollbackMemStore
}

func (m *resTestUserRepo) Create(_ context.Context, u *models.User) error {
	m.store.users[u.ID] = u
	return nil
}
func (m *resTestUserRepo) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	u, ok := m.store.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (m *resTestUserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return m.GetByID(ctx, id)
}
func (m *resTestUserRepo) GetByEmail(_ context.Context, _ string) (*models.User, error) {
	return nil, domain.ErrNotFound
}
func (m *resTestUserRepo) UpdateProfile(_ context.Context, _ uuid.UUID, _ string, _ *string) (*models.User, error) {
	return nil, nil
}
func (m *resTestUserRepo) UpdatePasswordAndBumpTokenVersion(_ context.Context, _ uuid.UUID, _ string) (*models.User, error) {
	return nil, nil
}
func (m *resTestUserRepo) UpdateStatus(_ context.Context, _ uuid.UUID, _ bool, _ bool) (*models.User, error) {
	return nil, nil
}
func (m *resTestUserRepo) List(_ context.Context, _ repositories.UserListFilter) ([]models.User, int64, error) {
	return nil, 0, nil
}

type resTestAuditRepo struct {
	store *rollbackMemStore
}

func (m *resTestAuditRepo) Create(_ context.Context, entry *models.AuditLog) error {
	m.store.auditEntries = append(m.store.auditEntries, entry)
	return nil
}

type resTestReservationRepo struct {
	store            *rollbackMemStore
	skipLockCategory uuid.UUID
}

func (m *resTestReservationRepo) CreateWithItems(_ context.Context, reservation *models.Reservation, items []models.ReservationItem) error {
	cp := *reservation
	copiedItems := make([]models.ReservationItem, len(items))
	copy(copiedItems, items)
	cp.Items = copiedItems
	m.store.reservations[reservation.ID] = &cp
	m.store.items[reservation.ID] = copiedItems
	reservation.Items = copiedItems
	return nil
}

func (m *resTestReservationRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Reservation, error) {
	res, ok := m.store.reservations[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *res
	return &cp, nil
}

func (m *resTestReservationRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Reservation, error) {
	return m.GetByID(ctx, id)
}

func (m *resTestReservationRepo) GetDetailByID(_ context.Context, id uuid.UUID) (*models.Reservation, error) {
	m.store.mu.Lock()
	defer m.store.mu.Unlock()

	res, ok := m.store.reservations[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *res
	if ev, evOk := m.store.events[cp.EventID]; evOk {
		evCp := *ev
		cp.Event = &evCp
	}
	rawItems := m.store.items[id]
	cp.Items = make([]models.ReservationItem, len(rawItems))
	for i, it := range rawItems {
		itemCp := it
		if cat, catOk := m.store.categories[it.TicketCategoryID]; catOk {
			catCp := *cat
			itemCp.TicketCategory = &catCp
		}
		cp.Items[i] = itemCp
	}
	return &cp, nil
}

func (m *resTestReservationRepo) ListItemsByReservationID(_ context.Context, reservationID uuid.UUID) ([]models.ReservationItem, error) {
	raw := m.store.items[reservationID]
	out := make([]models.ReservationItem, len(raw))
	copy(out, raw)
	sort.Slice(out, func(i, j int) bool {
		return out[i].TicketCategoryID.String() < out[j].TicketCategoryID.String()
	})
	return out, nil
}

func (m *resTestReservationRepo) UpdateStatus(_ context.Context, id uuid.UUID, status models.ReservationStatus) error {
	res, ok := m.store.reservations[id]
	if !ok {
		return domain.ErrNotFound
	}
	res.Status = status
	return nil
}

func (m *resTestReservationRepo) LockCategoriesByIDsForUpdate(_ context.Context, eventID uuid.UUID, categoryIDs []uuid.UUID) ([]models.TicketCategory, error) {
	sorted := make([]uuid.UUID, len(categoryIDs))
	copy(sorted, categoryIDs)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].String() < sorted[j].String()
	})
	m.store.lastLockedCatIDs = sorted

	out := make([]models.TicketCategory, 0, len(sorted))
	for _, id := range sorted {
		if id == m.skipLockCategory {
			continue
		}
		cat, ok := m.store.categories[id]
		if ok && cat.EventID == eventID {
			out = append(out, *cat)
		}
	}
	return out, nil
}

func (m *resTestReservationRepo) IncrementReservedQuantity(_ context.Context, categoryID uuid.UUID, delta int) error {
	cat, ok := m.store.categories[categoryID]
	if !ok {
		return domain.ErrNotFound
	}
	if cat.SoldQuantity+cat.ReservedQuantity+delta > cat.TotalQuantity {
		return domain.NewError(domain.ErrInsufficientInventory, "INSUFFICIENT_INVENTORY", "not enough tickets", nil)
	}
	cat.ReservedQuantity += delta
	return nil
}

func (m *resTestReservationRepo) DecrementReservedQuantity(_ context.Context, categoryID uuid.UUID, delta int) error {
	cat, ok := m.store.categories[categoryID]
	if !ok {
		return domain.ErrNotFound
	}
	if cat.ReservedQuantity < delta {
		return domain.ErrConflict
	}
	cat.ReservedQuantity -= delta
	return nil
}

func (m *resTestReservationRepo) LockAndCheckBlockingOrderForReservation(_ context.Context, reservationID uuid.UUID) (bool, error) {
	return m.store.blockingOrder[reservationID], nil
}

func (m *resTestReservationRepo) ExpireOverdueBatch(_ context.Context, now time.Time, batchSize int) (int64, error) {
	var count int64
	for _, res := range m.store.reservations {
		if res.Status == models.ReservationStatusActive && !res.ExpiresAt.After(now) {
			for _, it := range m.store.items[res.ID] {
				if cat, ok := m.store.categories[it.TicketCategoryID]; ok {
					cat.ReservedQuantity -= it.Quantity
				}
			}
			res.Status = models.ReservationStatusExpired
			count++
			if batchSize > 0 && int(count) >= batchSize {
				break
			}
		}
	}
	return count, nil
}

type resTestEventRepo struct {
	store *rollbackMemStore
}

func (f *resTestEventRepo) Create(_ context.Context, _ *models.Event) error { return nil }
func (f *resTestEventRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Event, error) {
	ev, ok := f.store.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *ev
	return &cp, nil
}
func (f *resTestEventRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Event, error) {
	return f.GetByID(ctx, id)
}
func (f *resTestEventRepo) GetByIDAndOrganizerID(_ context.Context, _, _ uuid.UUID) (*models.Event, error) {
	return nil, domain.ErrNotFound
}
func (f *resTestEventRepo) GetByIDAndOrganizerIDForUpdate(_ context.Context, _, _ uuid.UUID) (*models.Event, error) {
	return nil, domain.ErrNotFound
}
func (f *resTestEventRepo) Update(_ context.Context, e *models.Event) (*models.Event, error) {
	return e, nil
}
func (f *resTestEventRepo) ListPublic(_ context.Context, _ repositories.PublicEventListFilter) ([]repositories.PublicEventRecord, int64, error) {
	return nil, 0, nil
}
func (f *resTestEventRepo) GetPublicDetailByID(_ context.Context, _ uuid.UUID) (*repositories.PublicEventRecord, error) {
	return nil, domain.ErrNotFound
}
func (f *resTestEventRepo) ListByOrganizerID(_ context.Context, _ uuid.UUID, _ repositories.OrganizerEventListFilter) ([]repositories.OrganizerEventListRecord, int64, error) {
	return nil, 0, nil
}
func (f *resTestEventRepo) ListAdmin(_ context.Context, _ repositories.AdminEventListFilter) ([]repositories.AdminEventListRecord, int64, error) {
	return nil, 0, nil
}
func (f *resTestEventRepo) GetAdminDetailByID(_ context.Context, _ uuid.UUID) (*repositories.AdminEventListRecord, error) {
	return nil, domain.ErrNotFound
}
func (f *resTestEventRepo) UpdateReviewDecision(_ context.Context, _ uuid.UUID, _ models.EventStatus, _ *string, _ uuid.UUID, _ time.Time, _ *time.Time) (*models.Event, error) {
	return nil, nil
}
func (f *resTestEventRepo) SuspendCascade(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ string) (*repositories.SuspensionCascadeResult, error) {
	return nil, nil
}
func (f *resTestEventRepo) UnsuspendCascade(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ *string) (*repositories.UnsuspensionCascadeResult, error) {
	return nil, nil
}

func TestReservationServiceLifecycleAndGuards(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)
	customerID := uuid.New()
	otherCustomerID := uuid.New()
	deactivatedCustomerID := uuid.New()
	organizerID := uuid.New()
	eventID := uuid.New()
	catA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	catB := uuid.MustParse("99999999-9999-9999-9999-999999999999")
	catInactive := uuid.MustParse("55555555-5555-5555-5555-555555555555")
	catUSD := uuid.MustParse("77777777-7777-7777-7777-777777777777")

	store := &rollbackMemStore{
		users: map[uuid.UUID]*models.User{
			customerID:            {ID: customerID, Role: models.RoleCustomer, IsActive: true},
			otherCustomerID:       {ID: otherCustomerID, Role: models.RoleCustomer, IsActive: true},
			deactivatedCustomerID: {ID: deactivatedCustomerID, Role: models.RoleCustomer, IsActive: false},
			organizerID:           {ID: organizerID, Role: models.RoleOrganizer, IsActive: true},
		},
		events: map[uuid.UUID]*models.Event{
			eventID: {
				ID:        eventID,
				Name:      "Ethio Jazz Gala",
				Status:    models.EventStatusApproved,
				StartDate: fixedNow.Add(24 * time.Hour),
				Location:  "Millennium Hall",
				Capacity:  500,
			},
		},
		categories: map[uuid.UUID]*models.TicketCategory{
			catA: {
				ID:            catA,
				EventID:       eventID,
				Name:          "Normal",
				Price:         "500.00",
				Currency:      "ETB",
				TotalQuantity: 10,
				IsActive:      true,
			},
			catB: {
				ID:            catB,
				EventID:       eventID,
				Name:          "VIP",
				Price:         "19.99",
				Currency:      "ETB",
				TotalQuantity: 5,
				IsActive:      true,
			},
			catInactive: {
				ID:            catInactive,
				EventID:       eventID,
				Name:          "Early Bird",
				Price:         "250.00",
				Currency:      "ETB",
				TotalQuantity: 5,
				IsActive:      false,
			},
			catUSD: {
				ID:            catUSD,
				EventID:       eventID,
				Name:          "Foreign Tier",
				Price:         "50.00",
				Currency:      "USD",
				TotalQuantity: 5,
				IsActive:      true,
			},
		},
		reservations:  make(map[uuid.UUID]*models.Reservation),
		items:         make(map[uuid.UUID][]models.ReservationItem),
		blockingOrder: make(map[uuid.UUID]bool),
	}

	resRepo := &resTestReservationRepo{store: store}
	svc, err := NewReservationService(
		store,
		&resTestUserRepo{store: store},
		&resTestEventRepo{store: store},
		resRepo,
		&resTestAuditRepo{store: store},
		10*time.Minute,
		"ETB",
	)
	require.NoError(t, err)
	svc.SetClock(func() time.Time { return fixedNow })

	ctx := context.Background()

	// 1. Rejects nil UUID inputs, out-of-range quantities, non-CUSTOMER role (403), and deactivated customer account (403 ACCOUNT_DEACTIVATED)
	_, err = svc.CreateReservation(ctx, uuid.Nil, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catA.String(), Quantity: 1}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrUnauthorized)

	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catA.String(), Quantity: 1000001}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrValidation)

	_, err = svc.GetReservation(ctx, customerID, uuid.Nil)
	require.ErrorIs(t, err, domain.ErrValidation)

	err = svc.CancelReservation(ctx, customerID, uuid.Nil, nil)
	require.ErrorIs(t, err, domain.ErrValidation)

	_, err = svc.CreateReservation(ctx, organizerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catA.String(), Quantity: 1}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = svc.CreateReservation(ctx, deactivatedCustomerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catA.String(), Quantity: 1}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrForbidden)

	// 2. Rejects duplicate ticket_category_id in request
	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items: []dto.CreateReservationItemRequest{
			{TicketCategoryID: catA.String(), Quantity: 1},
			{TicketCategoryID: catA.String(), Quantity: 2},
		},
	}, nil)
	require.ErrorIs(t, err, domain.ErrConflict)

	// 3. Rejects inactive ticket category and incompatible currency categories (rolling back catA)
	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catInactive.String(), Quantity: 1}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrConflict)

	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items: []dto.CreateReservationItemRequest{
			{TicketCategoryID: catA.String(), Quantity: 1},
			{TicketCategoryID: catUSD.String(), Quantity: 1},
		},
	}, nil)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, 0, store.categories[catA].ReservedQuantity)

	// 4. Rejects insufficient inventory and rolls back earlier category increments atomically
	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items: []dto.CreateReservationItemRequest{
			{TicketCategoryID: catA.String(), Quantity: 2},
			{TicketCategoryID: catB.String(), Quantity: 99},
		},
	}, nil)
	require.ErrorIs(t, err, domain.ErrInsufficientInventory)
	require.Equal(t, 0, store.categories[catA].ReservedQuantity)

	// 5. Creates multi-category hold in ascending UUID lock order (catB passed first, locked after catA)
	created, err := svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items: []dto.CreateReservationItemRequest{
			{TicketCategoryID: catB.String(), Quantity: 3},
			{TicketCategoryID: catA.String(), Quantity: 2},
		},
	}, nil)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{catA, catB}, store.lastLockedCatIDs)
	require.Equal(t, models.ReservationStatusActive, created.Status)
	require.False(t, created.IsExpired)
	require.Equal(t, "1059.97", created.TotalAmount) // 2*500.00 + 3*19.99
	require.Equal(t, fixedNow.Add(10*time.Minute), created.ExpiresAt)
	require.Equal(t, 2, store.categories[catA].ReservedQuantity)
	require.Equal(t, 3, store.categories[catB].ReservedQuantity)

	// 6. GetReservation enforces customer ownership (403 for another customer, 200 for owner) and sets IsExpired when past due
	_, err = svc.GetReservation(ctx, otherCustomerID, created.ID)
	require.ErrorIs(t, err, domain.ErrForbidden)

	fetched, err := svc.GetReservation(ctx, customerID, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, fetched.ID)
	require.False(t, fetched.IsExpired)

	// Advance clock past expires_at: GetReservation reports IsExpired=true while DB status remains ACTIVE until sweeper runs
	svc.SetClock(func() time.Time { return fixedNow.Add(11 * time.Minute) })
	pastFetched, err := svc.GetReservation(ctx, customerID, created.ID)
	require.NoError(t, err)
	require.True(t, pastFetched.IsExpired)
	require.Equal(t, models.ReservationStatusActive, pastFetched.Status)

	// Attempting to cancel an already-expired reservation fails with ErrInvalidStateTransition
	err = svc.CancelReservation(ctx, customerID, created.ID, nil)
	require.ErrorIs(t, err, domain.ErrInvalidStateTransition)

	// Reset clock within TTL and verify cancellation fails if any category fails to lock
	svc.SetClock(func() time.Time { return fixedNow.Add(2 * time.Minute) })
	resRepo.skipLockCategory = catB
	err = svc.CancelReservation(ctx, customerID, created.ID, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "locked 1 of 2 categories")
	resRepo.skipLockCategory = uuid.Nil

	// 7. CancelReservation enforces ownership, releases reserved_quantity, and blocks second cancel
	err = svc.CancelReservation(ctx, otherCustomerID, created.ID, nil)
	require.ErrorIs(t, err, domain.ErrForbidden)

	require.NoError(t, svc.CancelReservation(ctx, customerID, created.ID, nil))
	require.Equal(t, 0, store.categories[catA].ReservedQuantity)
	require.Equal(t, 0, store.categories[catB].ReservedQuantity)

	err = svc.CancelReservation(ctx, customerID, created.ID, nil)
	require.ErrorIs(t, err, domain.ErrInvalidStateTransition)

	// 8. Rejects reservation when event is SUSPENDED or start_date <= now (BR-02)
	store.events[eventID].Status = models.EventStatusSuspended
	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catA.String(), Quantity: 1}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrConflict)

	store.events[eventID].Status = models.EventStatusApproved
	store.events[eventID].StartDate = fixedNow.Add(2 * time.Minute)
	_, err = svc.CreateReservation(ctx, customerID, dto.CreateReservationRequest{
		EventID: eventID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catA.String(), Quantity: 1}},
	}, nil)
	require.ErrorIs(t, err, domain.ErrConflict)

	require.Len(t, store.auditEntries, 2)
	require.Equal(t, "RESERVATION_CREATED", store.auditEntries[0].Action)
	require.Equal(t, "RESERVATION_CANCELLED", store.auditEntries[1].Action)
}

func TestReservationServiceConcurrencyAndCancelVsExpiryRace(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)
	eventID := uuid.New()
	catID := uuid.New()

	store := &rollbackMemStore{
		users: make(map[uuid.UUID]*models.User),
		events: map[uuid.UUID]*models.Event{
			eventID: {
				ID:        eventID,
				Name:      "Concurrent Stadium Match",
				Status:    models.EventStatusApproved,
				StartDate: fixedNow.Add(48 * time.Hour),
				Location:  "Addis Ababa Stadium",
				Capacity:  100,
			},
		},
		categories: map[uuid.UUID]*models.TicketCategory{
			catID: {
				ID:            catID,
				EventID:       eventID,
				Name:          "General",
				Price:         "300.00",
				Currency:      "ETB",
				TotalQuantity: 5,
				IsActive:      true,
			},
		},
		reservations:  make(map[uuid.UUID]*models.Reservation),
		items:         make(map[uuid.UUID][]models.ReservationItem),
		blockingOrder: make(map[uuid.UUID]bool),
	}

	const workers = 15
	customerIDs := make([]uuid.UUID, workers)
	for i := 0; i < workers; i++ {
		cid := uuid.New()
		customerIDs[i] = cid
		store.users[cid] = &models.User{ID: cid, Role: models.RoleCustomer, IsActive: true}
	}

	resRepo := &resTestReservationRepo{store: store}
	svc, err := NewReservationService(
		store,
		&resTestUserRepo{store: store},
		&resTestEventRepo{store: store},
		resRepo,
		&resTestAuditRepo{store: store},
		10*time.Minute,
		"ETB",
	)
	require.NoError(t, err)
	svc.SetClock(func() time.Time { return fixedNow })

	ctx := context.Background()
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, workers)
	createdIDs := make([]uuid.UUID, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			resp, createErr := svc.CreateReservation(ctx, customerIDs[idx], dto.CreateReservationRequest{
				EventID: eventID.String(),
				Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catID.String(), Quantity: 1}},
			}, nil)
			errs[idx] = createErr
			if resp != nil {
				createdIDs[idx] = resp.ID
			}
		}(i)
	}

	close(start)
	wg.Wait()

	var succeeded int
	var targetResID uuid.UUID
	var targetCustID uuid.UUID
	for i, createErr := range errs {
		if createErr == nil {
			succeeded++
			targetResID = createdIDs[i]
			targetCustID = customerIDs[i]
		} else {
			require.ErrorIs(t, createErr, domain.ErrInsufficientInventory)
		}
	}
	require.Equal(t, 5, succeeded)
	require.Equal(t, 5, store.categories[catID].ReservedQuantity)

	// Make targetResID expire 1 minute earlier than the other 4 holds so only targetResID is due at expiryTime.
	expiryTime := fixedNow.Add(9 * time.Minute)
	store.reservations[targetResID].ExpiresAt = expiryTime
	// Set service clock 1ms before expiryTime so CancelReservation is still eligible and races directly with ExpireOverdueBatch.
	svc.SetClock(func() time.Time { return expiryTime.Add(-time.Millisecond) })

	raceStart := make(chan struct{})
	var raceWG sync.WaitGroup
	var cancelErr error
	var expiredCount int64
	var sweepErr error

	raceWG.Add(2)
	go func() {
		defer raceWG.Done()
		<-raceStart
		cancelErr = svc.CancelReservation(ctx, targetCustID, targetResID, nil)
	}()
	go func() {
		defer raceWG.Done()
		<-raceStart
		sweepErr = store.WithinTransaction(ctx, func(txCtx context.Context) error {
			var e error
			expiredCount, e = resRepo.ExpireOverdueBatch(txCtx, expiryTime, 100)
			return e
		})
	}()

	close(raceStart)
	raceWG.Wait()

	require.NoError(t, sweepErr)
	// Exactly one of CancelReservation or ExpireOverdueBatch transitions targetResID, and inventory drops from 5 -> 4 (never 3).
	if cancelErr == nil {
		require.Equal(t, int64(0), expiredCount)
		require.Equal(t, models.ReservationStatusCancelled, store.reservations[targetResID].Status)
	} else {
		require.ErrorIs(t, cancelErr, domain.ErrInvalidStateTransition)
		require.Equal(t, int64(1), expiredCount)
		require.Equal(t, models.ReservationStatusExpired, store.reservations[targetResID].Status)
	}
	require.Equal(t, 4, store.categories[catID].ReservedQuantity)
}

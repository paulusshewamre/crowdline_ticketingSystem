package services

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type ticketTestTxManager struct{}

func (ticketTestTxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type ownedTicketEntry struct {
	customerID uuid.UUID
	record     repositories.TicketSummaryRecord
}

type memTicketStore struct {
	mu      sync.Mutex
	tickets map[uuid.UUID]ownedTicketEntry
}

func newMemTicketStore() *memTicketStore {
	return &memTicketStore{
		tickets: make(map[uuid.UUID]ownedTicketEntry),
	}
}

func (m *memTicketStore) CreateBatch(_ context.Context, tickets []models.Ticket) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range tickets {
		m.tickets[t.ID] = ownedTicketEntry{
			customerID: uuid.New(),
			record: repositories.TicketSummaryRecord{
				Ticket:         t,
				OrderID:        uuid.New(),
				OrderNumber:    "ORD-2026-TEST0001",
				OrderStatus:    models.OrderStatusConfirmed,
				EventID:        uuid.New(),
				EventName:      "Addis Tech Summit",
				EventStartDate: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
				EventLocation:  "Millennium Hall",
				TicketCategory: "VIP",
				UnitPrice:      "500.00",
				Currency:       "ETB",
			},
		}
	}
	return nil
}

func (m *memTicketStore) ListByCustomerID(_ context.Context, customerID uuid.UUID, _ repositories.TicketListFilter) ([]repositories.TicketSummaryRecord, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]repositories.TicketSummaryRecord, 0)
	for _, entry := range m.tickets {
		if entry.customerID == customerID {
			out = append(out, entry.record)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memTicketStore) GetDetailByIDAndCustomerID(_ context.Context, ticketID, customerID uuid.UUID) (*repositories.TicketSummaryRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.tickets[ticketID]
	if !ok || entry.customerID != customerID {
		return nil, domain.ErrNotFound
	}
	cp := entry.record
	return &cp, nil
}

func (m *memTicketStore) GetSummaryByID(_ context.Context, ticketID uuid.UUID) (*repositories.TicketSummaryRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.tickets[ticketID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := entry.record
	return &cp, nil
}

func (m *memTicketStore) GetByQRTokenHashForUpdate(_ context.Context, tokenHash string) (*models.Ticket, uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, entry := range m.tickets {
		if entry.record.Ticket.QRTokenHash == tokenHash {
			t := entry.record.Ticket
			return &t, entry.record.EventID, nil
		}
	}
	return nil, uuid.Nil, domain.ErrNotFound
}

func (m *memTicketStore) GetByTicketNumberForUpdate(_ context.Context, ticketNumber string) (*models.Ticket, uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, entry := range m.tickets {
		if entry.record.Ticket.TicketNumber == ticketNumber {
			t := entry.record.Ticket
			return &t, entry.record.EventID, nil
		}
	}
	return nil, uuid.Nil, domain.ErrNotFound
}

func (m *memTicketStore) MarkUsedIfValid(_ context.Context, ticketID uuid.UUID, checkedInAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.tickets[ticketID]
	if !ok || entry.record.Ticket.Status != models.TicketStatusValid {
		return false, nil
	}
	entry.record.Ticket.Status = models.TicketStatusUsed
	ts := checkedInAt.UTC()
	entry.record.Ticket.CheckedInAt = &ts
	m.tickets[ticketID] = entry
	return true, nil
}

func (m *memTicketStore) LockByOrderIDForUpdate(_ context.Context, _ uuid.UUID) ([]models.Ticket, error) {
	return nil, nil
}

func (m *memTicketStore) CancelByOrderID(_ context.Context, _ uuid.UUID) (int64, error) {
	return 0, nil
}

type stubUserRepo struct {
	users map[uuid.UUID]*models.User
}

func (s *stubUserRepo) Create(_ context.Context, _ *models.User) error { return nil }
func (s *stubUserRepo) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	if u, ok := s.users[id]; ok {
		return u, nil
	}
	return nil, domain.ErrNotFound
}
func (s *stubUserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return s.GetByID(ctx, id)
}
func (s *stubUserRepo) GetByEmail(_ context.Context, _ string) (*models.User, error) {
	return nil, domain.ErrNotFound
}
func (s *stubUserRepo) UpdateProfile(_ context.Context, _ uuid.UUID, _ string, _ *string) (*models.User, error) {
	return nil, nil
}
func (s *stubUserRepo) UpdatePasswordAndBumpTokenVersion(_ context.Context, _ uuid.UUID, _ string) (*models.User, error) {
	return nil, nil
}
func (s *stubUserRepo) UpdateStatus(_ context.Context, _ uuid.UUID, _ bool, _ bool) (*models.User, error) {
	return nil, nil
}
func (s *stubUserRepo) List(_ context.Context, _ repositories.UserListFilter) ([]models.User, int64, error) {
	return nil, 0, nil
}

type stubEventRepoForTicket struct {
	events map[uuid.UUID]*models.Event
}

func (s *stubEventRepoForTicket) Create(_ context.Context, _ *models.Event) error { return nil }
func (s *stubEventRepoForTicket) GetByID(_ context.Context, id uuid.UUID) (*models.Event, error) {
	if e, ok := s.events[id]; ok {
		return e, nil
	}
	return nil, domain.ErrNotFound
}
func (s *stubEventRepoForTicket) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Event, error) {
	return s.GetByID(ctx, id)
}
func (s *stubEventRepoForTicket) GetByIDAndOrganizerID(_ context.Context, _, _ uuid.UUID) (*models.Event, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) GetByIDAndOrganizerIDForUpdate(_ context.Context, _, _ uuid.UUID) (*models.Event, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) Update(_ context.Context, _ *models.Event) (*models.Event, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) ListPublic(_ context.Context, _ repositories.PublicEventListFilter) ([]repositories.PublicEventRecord, int64, error) {
	return nil, 0, nil
}
func (s *stubEventRepoForTicket) GetPublicDetailByID(_ context.Context, _ uuid.UUID) (*repositories.PublicEventRecord, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) ListByOrganizerID(_ context.Context, _ uuid.UUID, _ repositories.OrganizerEventListFilter) ([]repositories.OrganizerEventListRecord, int64, error) {
	return nil, 0, nil
}
func (s *stubEventRepoForTicket) ListAdmin(_ context.Context, _ repositories.AdminEventListFilter) ([]repositories.AdminEventListRecord, int64, error) {
	return nil, 0, nil
}
func (s *stubEventRepoForTicket) GetAdminDetailByID(_ context.Context, _ uuid.UUID) (*repositories.AdminEventListRecord, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) UpdateReviewDecision(_ context.Context, _ uuid.UUID, _ models.EventStatus, _ *string, _ uuid.UUID, _ time.Time, _ *time.Time) (*models.Event, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) SuspendCascade(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ string) (*repositories.SuspensionCascadeResult, error) {
	return nil, nil
}
func (s *stubEventRepoForTicket) UnsuspendCascade(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time, _ *string) (*repositories.UnsuspensionCascadeResult, error) {
	return nil, nil
}

type ticketTestAuditRepo struct {
	fail bool
}

func (f ticketTestAuditRepo) Create(_ context.Context, _ *models.AuditLog) error {
	if f.fail {
		return errors.New("audit insert failed")
	}
	return nil
}

func TestTicketOwnershipPDFAndCheckInEdgeCases(t *testing.T) {
	signer, err := utils.NewQRSigner("v1:test-qr-secret-key")
	require.NoError(t, err)

	ticketNum := "TKT-V1-CHECKIN-001"
	qrPayload, tokenHash, err := signer.SignTicketQR(ticketNum)
	require.NoError(t, err)

	eventID := uuid.New()
	otherEventID := uuid.New()
	customerID := uuid.New()
	otherCustomerID := uuid.New()
	inactiveAdminID := uuid.New()
	adminID := uuid.New()
	ticketID := uuid.New()

	store := newMemTicketStore()
	store.tickets[ticketID] = ownedTicketEntry{
		customerID: customerID,
		record: repositories.TicketSummaryRecord{
			Ticket: models.Ticket{
				ID:             ticketID,
				TicketNumber:   ticketNum,
				OrderItemID:    uuid.New(),
				TicketSequence: 1,
				QRPayload:      qrPayload,
				QRTokenHash:    tokenHash,
				Status:         models.TicketStatusValid,
				IssuedAt:       time.Now().UTC(),
			},
			OrderID:        uuid.New(),
			OrderNumber:    "ORD-2026-00010001",
			OrderStatus:    models.OrderStatusConfirmed,
			EventID:        eventID,
			EventName:      "አዲስ አበባ የሙዚቃ ፌስቲቫል",
			EventStartDate: time.Date(2026, 12, 25, 19, 0, 0, 0, time.UTC),
			EventLocation:  "ሚሊኒየም አዳራሽ",
			TicketCategory: "VIP",
			UnitPrice:      "1000.00",
			Currency:       "ETB",
		},
	}

	users := &stubUserRepo{users: map[uuid.UUID]*models.User{
		customerID:      {ID: customerID, Role: models.RoleCustomer, IsActive: true},
		otherCustomerID: {ID: otherCustomerID, Role: models.RoleCustomer, IsActive: true},
		inactiveAdminID: {ID: inactiveAdminID, Role: models.RoleAdmin, IsActive: false},
		adminID:         {ID: adminID, Role: models.RoleAdmin, IsActive: true},
	}}
	events := &stubEventRepoForTicket{events: map[uuid.UUID]*models.Event{
		eventID:      {ID: eventID, Name: "አዲስ አበባ የሙዚቃ ፌስቲቫል", Status: models.EventStatusApproved},
		otherEventID: {ID: otherEventID, Name: "Other Event", Status: models.EventStatusApproved},
	}}

	svc, err := NewTicketService(ticketTestTxManager{}, users, events, nil, store, ticketTestAuditRepo{}, signer)
	require.NoError(t, err)

	_, err = svc.GetMyTicket(context.Background(), otherCustomerID, ticketID)
	require.ErrorIs(t, err, domain.ErrNotFound)

	_, _, err = svc.DownloadTicketPDF(context.Background(), otherCustomerID, ticketID)
	require.ErrorIs(t, err, domain.ErrNotFound)

	pdfBytes, filename, err := svc.DownloadTicketPDF(context.Background(), customerID, ticketID)
	require.NoError(t, err)
	require.Contains(t, filename, ticketNum)
	require.True(t, bytes.HasPrefix(pdfBytes, []byte("%PDF-")))

	_, err = svc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleAdmin, eventID, dto.VerifyTicketRequest{
		QRPayload:    qrPayload,
		TicketNumber: ticketNum,
	}, nil)
	var domErr *domain.Error
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "AMBIGUOUS_TICKET_IDENTIFIER", domErr.Code)

	_, err = svc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleCustomer, eventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "ROLE_MISMATCH", domErr.Code)

	_, err = svc.VerifyAndCheckInTicket(context.Background(), customerID, models.RoleCustomer, eventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "FORBIDDEN", domErr.Code)

	_, err = svc.VerifyAndCheckInTicket(context.Background(), inactiveAdminID, models.RoleAdmin, eventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "ACCOUNT_DEACTIVATED", domErr.Code)

	_, err = svc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleAdmin, otherEventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "TICKET_EVENT_MISMATCH", domErr.Code)

	failingSvc, err := NewTicketService(ticketTestTxManager{}, users, events, nil, store, ticketTestAuditRepo{fail: true}, signer)
	require.NoError(t, err)
	_, err = failingSvc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleAdmin, eventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.Error(t, err)
	resetEntry := store.tickets[ticketID]
	resetEntry.record.Ticket.Status = models.TicketStatusValid
	resetEntry.record.Ticket.CheckedInAt = nil
	store.tickets[ticketID] = resetEntry

	chkResp, err := svc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleAdmin, eventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.NoError(t, err)
	require.True(t, chkResp.CheckedIn)
	require.Equal(t, models.TicketStatusUsed, chkResp.Ticket.Status)

	_, err = svc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleAdmin, eventID, dto.VerifyTicketRequest{
		QRPayload: qrPayload,
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "TICKET_ALREADY_USED", domErr.Code)

	entry := store.tickets[ticketID]
	entry.record.Ticket.Status = models.TicketStatusSuspended
	store.tickets[ticketID] = entry
	_, _, err = svc.DownloadTicketPDF(context.Background(), customerID, ticketID)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "TICKET_NOT_AVAILABLE", domErr.Code)

	entry.record.Ticket.Status = models.TicketStatusCancelled
	store.tickets[ticketID] = entry
	_, _, err = svc.DownloadTicketPDF(context.Background(), customerID, ticketID)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "TICKET_NOT_AVAILABLE", domErr.Code)

	t2Num := "TKT-V1-CONCUR-002"
	t2Payload, t2Hash, err := signer.SignTicketQR(t2Num)
	require.NoError(t, err)
	t2ID := uuid.New()
	store.tickets[t2ID] = ownedTicketEntry{
		customerID: customerID,
		record: repositories.TicketSummaryRecord{
			Ticket: models.Ticket{
				ID:           t2ID,
				TicketNumber: t2Num,
				QRPayload:    t2Payload,
				QRTokenHash:  t2Hash,
				Status:       models.TicketStatusValid,
				IssuedAt:     time.Now().UTC(),
			},
			OrderStatus: models.OrderStatusConfirmed,
			EventID:     eventID,
			EventName:   "አዲስ አበባ የሙዚቃ ፌስቲቫል",
		},
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var successCount, conflictCount int
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, vErr := svc.VerifyAndCheckInTicket(context.Background(), adminID, models.RoleAdmin, eventID, dto.VerifyTicketRequest{
				QRPayload: t2Payload,
			}, nil)
			mu.Lock()
			defer mu.Unlock()
			if vErr == nil && res != nil && res.CheckedIn {
				successCount++
			} else {
				conflictCount++
			}
		}()
	}
	wg.Wait()
	require.Equal(t, 1, successCount)
	require.Equal(t, 5, conflictCount)
}

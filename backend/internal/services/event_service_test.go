package services

import (
	"bytes"
	"context"
	"io"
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

type evStubTxManager struct{}

func (evStubTxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type evMemUserRepo struct {
	mu    sync.RWMutex
	users map[uuid.UUID]models.User
}

func newMemUserRepo() *evMemUserRepo {
	return &evMemUserRepo{users: make(map[uuid.UUID]models.User)}
}

func (r *evMemUserRepo) Create(_ context.Context, u *models.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	r.users[u.ID] = *u
	return nil
}

func (r *evMemUserRepo) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := u
	return &cp, nil
}

func (r *evMemUserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return r.GetByID(ctx, id)
}

func (r *evMemUserRepo) GetByEmail(_ context.Context, email string) (*models.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.users {
		if u.Email == email {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *evMemUserRepo) UpdateProfile(_ context.Context, id uuid.UUID, fullName string, phone *string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.FullName = fullName
	u.Phone = phone
	r.users[id] = u
	cp := u
	return &cp, nil
}

func (r *evMemUserRepo) UpdatePasswordAndBumpTokenVersion(_ context.Context, id uuid.UUID, hash string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.PasswordHash = hash
	u.TokenVersion++
	r.users[id] = u
	cp := u
	return &cp, nil
}

func (r *evMemUserRepo) UpdateStatus(_ context.Context, id uuid.UUID, isActive bool, bump bool) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.IsActive = isActive
	if bump {
		u.TokenVersion++
	}
	r.users[id] = u
	cp := u
	return &cp, nil
}

func (r *evMemUserRepo) List(_ context.Context, _ repositories.UserListFilter) ([]models.User, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]models.User, 0, len(r.users))
	for _, u := range r.users {
		out = append(out, u)
	}
	return out, int64(len(out)), nil
}

type evMemOrganizerRepo struct {
	mu       sync.RWMutex
	profiles map[uuid.UUID]models.OrganizerProfile
}

func newMemOrganizerRepo() *evMemOrganizerRepo {
	return &evMemOrganizerRepo{profiles: make(map[uuid.UUID]models.OrganizerProfile)}
}

func (r *evMemOrganizerRepo) CreateProfile(_ context.Context, p *models.OrganizerProfile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	r.profiles[p.ID] = *p
	return nil
}

func (r *evMemOrganizerRepo) GetByUserID(_ context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.profiles {
		if p.UserID == userID {
			cp := p
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *evMemOrganizerRepo) GetByUserIDForUpdate(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByUserID(ctx, userID)
}

func (r *evMemOrganizerRepo) GetByID(_ context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.profiles[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := p
	return &cp, nil
}

func (r *evMemOrganizerRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByID(ctx, id)
}

func (r *evMemOrganizerRepo) GetAdminDetailByID(ctx context.Context, id uuid.UUID) (*repositories.OrganizerListRecord, error) {
	p, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &repositories.OrganizerListRecord{Profile: *p, OwnerID: p.UserID}, nil
}

func (r *evMemOrganizerRepo) UpdateProfile(_ context.Context, p *models.OrganizerProfile) (*models.OrganizerProfile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.profiles[p.ID] = *p
	cp := *p
	return &cp, nil
}

func (r *evMemOrganizerRepo) UpdateApprovalStatus(_ context.Context, id uuid.UUID, status models.ApprovalStatus, reason *string, reviewedBy uuid.UUID, reviewedAt time.Time) (*models.OrganizerProfile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.profiles[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	p.ApprovalStatus = status
	p.RejectionReason = reason
	p.ReviewedBy = &reviewedBy
	p.ReviewedAt = &reviewedAt
	r.profiles[id] = p
	cp := p
	return &cp, nil
}

func (r *evMemOrganizerRepo) List(_ context.Context, _ repositories.OrganizerListFilter) ([]repositories.OrganizerListRecord, int64, error) {
	return nil, 0, nil
}

type memEventStore struct {
	mu             sync.RWMutex
	events         map[uuid.UUID]models.Event
	docs           map[uuid.UUID]models.EventDocument
	imgs           map[uuid.UUID]models.EventImage
	cats           map[uuid.UUID]models.TicketCategory
	historicalRefs map[uuid.UUID]bool
	notifs         []models.Notification
	audits         []models.AuditLog
	files          map[string][]byte
}

func newMemEventStore() *memEventStore {
	return &memEventStore{
		events:         make(map[uuid.UUID]models.Event),
		docs:           make(map[uuid.UUID]models.EventDocument),
		imgs:           make(map[uuid.UUID]models.EventImage),
		cats:           make(map[uuid.UUID]models.TicketCategory),
		historicalRefs: make(map[uuid.UUID]bool),
		files:          make(map[string][]byte),
	}
}

func (s *memEventStore) Save(_ context.Context, key string, r io.Reader) (int64, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[key] = data
	return int64(len(data)), nil
}

func (s *memEventStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, ok := s.files[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *memEventStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.files, key)
	return nil
}

func (s *memEventStore) Create(_ context.Context, e *models.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	now := time.Now().UTC()
	if e.CreatedAt.IsZero() {
		e.CreatedAt = now
	}
	e.UpdatedAt = now
	s.events[e.ID] = *e
	return nil
}

func (s *memEventStore) GetByID(_ context.Context, id uuid.UUID) (*models.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := e
	return &cp, nil
}

func (s *memEventStore) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Event, error) {
	return s.GetByID(ctx, id)
}

func (s *memEventStore) GetByIDAndOrganizerID(_ context.Context, id, orgID uuid.UUID) (*models.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.events[id]
	if !ok || e.OrganizerID != orgID {
		return nil, domain.ErrNotFound
	}
	cp := e
	return &cp, nil
}

func (s *memEventStore) GetByIDAndOrganizerIDForUpdate(ctx context.Context, id, orgID uuid.UUID) (*models.Event, error) {
	return s.GetByIDAndOrganizerID(ctx, id, orgID)
}

func (s *memEventStore) Update(_ context.Context, e *models.Event) (*models.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.events[e.ID]; !ok {
		return nil, domain.ErrNotFound
	}
	e.UpdatedAt = time.Now().UTC()
	s.events[e.ID] = *e
	cp := *e
	return &cp, nil
}

func (s *memEventStore) ListPublic(_ context.Context, filter repositories.PublicEventListFilter) ([]repositories.PublicEventRecord, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]repositories.PublicEventRecord, 0)
	for _, e := range s.events {
		if e.Status != models.EventStatusApproved {
			continue
		}
		if filter.Category != nil && e.Category != *filter.Category {
			continue
		}
		out = append(out, repositories.PublicEventRecord{
			Event:         e,
			OrganizerID:   e.OrganizerID,
			OrganizerName: "Verified Org",
		})
	}
	return out, int64(len(out)), nil
}

func (s *memEventStore) GetPublicDetailByID(_ context.Context, id uuid.UUID) (*repositories.PublicEventRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.events[id]
	if !ok || e.Status != models.EventStatusApproved {
		return nil, domain.ErrNotFound
	}
	return &repositories.PublicEventRecord{
		Event:         e,
		OrganizerID:   e.OrganizerID,
		OrganizerName: "Verified Org",
	}, nil
}

func (s *memEventStore) ListByOrganizerID(_ context.Context, orgID uuid.UUID, filter repositories.OrganizerEventListFilter) ([]repositories.OrganizerEventListRecord, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]repositories.OrganizerEventListRecord, 0)
	for _, e := range s.events {
		if e.OrganizerID != orgID {
			continue
		}
		if filter.Status != nil && e.Status != *filter.Status {
			continue
		}
		out = append(out, repositories.OrganizerEventListRecord{Event: e})
	}
	return out, int64(len(out)), nil
}

func (s *memEventStore) ListAdmin(_ context.Context, filter repositories.AdminEventListFilter) ([]repositories.AdminEventListRecord, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]repositories.AdminEventListRecord, 0)
	for _, e := range s.events {
		if filter.Status != nil && e.Status != *filter.Status {
			continue
		}
		out = append(out, repositories.AdminEventListRecord{Event: e, OrganizerName: "Verified Org"})
	}
	return out, int64(len(out)), nil
}

func (s *memEventStore) GetAdminDetailByID(_ context.Context, id uuid.UUID) (*repositories.AdminEventListRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &repositories.AdminEventListRecord{Event: e, OrganizerName: "Verified Org"}, nil
}

func (s *memEventStore) UpdateReviewDecision(_ context.Context, id uuid.UUID, status models.EventStatus, comments *string, reviewedBy uuid.UUID, reviewedAt time.Time, publishedAt *time.Time) (*models.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	e.Status = status
	e.ReviewComments = comments
	e.ReviewedBy = &reviewedBy
	e.ReviewedAt = &reviewedAt
	if publishedAt != nil && e.PublishedAt == nil {
		e.PublishedAt = publishedAt
	}
	s.events[id] = e
	cp := e
	return &cp, nil
}

func (s *memEventStore) SuspendCascade(_ context.Context, id uuid.UUID, suspendedBy uuid.UUID, suspendedAt time.Time, reason string) (*repositories.SuspensionCascadeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	e.Status = models.EventStatusSuspended
	e.SuspendedBy = &suspendedBy
	e.SuspendedAt = &suspendedAt
	e.SuspensionReason = &reason
	s.events[id] = e
	cp := e
	return &repositories.SuspensionCascadeResult{Event: &cp}, nil
}

func (s *memEventStore) UnsuspendCascade(_ context.Context, id uuid.UUID, reviewedBy uuid.UUID, reviewedAt time.Time, comments *string) (*repositories.UnsuspensionCascadeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	e.Status = models.EventStatusApproved
	e.SuspendedBy = nil
	e.SuspendedAt = nil
	e.SuspensionReason = nil
	e.ReviewedBy = &reviewedBy
	e.ReviewedAt = &reviewedAt
	if comments != nil {
		e.ReviewComments = comments
	}
	s.events[id] = e
	cp := e
	return &repositories.UnsuspensionCascadeResult{Event: &cp}, nil
}

type memEventDocRepo struct{ store *memEventStore }

func (r memEventDocRepo) Create(_ context.Context, doc *models.EventDocument) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if doc.ID == uuid.Nil {
		doc.ID = uuid.New()
	}
	if doc.UploadedAt.IsZero() {
		doc.UploadedAt = time.Now().UTC()
	}
	r.store.docs[doc.ID] = *doc
	return nil
}

func (r memEventDocRepo) ListByEventID(_ context.Context, eventID uuid.UUID) ([]models.EventDocument, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	out := make([]models.EventDocument, 0)
	for _, d := range r.store.docs {
		if d.EventID == eventID {
			out = append(out, d)
		}
	}
	return out, nil
}

func (r memEventDocRepo) CountByEventID(_ context.Context, eventID uuid.UUID) (int64, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	var c int64
	for _, d := range r.store.docs {
		if d.EventID == eventID {
			c++
		}
	}
	return c, nil
}

func (r memEventDocRepo) GetByIDAndEventID(_ context.Context, id, eventID uuid.UUID) (*models.EventDocument, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	d, ok := r.store.docs[id]
	if !ok || d.EventID != eventID {
		return nil, domain.ErrNotFound
	}
	cp := d
	return &cp, nil
}

func (r memEventDocRepo) DeleteByIDAndEventID(_ context.Context, id, eventID uuid.UUID) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	d, ok := r.store.docs[id]
	if !ok || d.EventID != eventID {
		return domain.ErrNotFound
	}
	delete(r.store.docs, id)
	return nil
}

type memEventImgRepo struct{ store *memEventStore }

func (r memEventImgRepo) Create(_ context.Context, img *models.EventImage) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if img.ID == uuid.Nil {
		img.ID = uuid.New()
	}
	if img.UploadedAt.IsZero() {
		img.UploadedAt = time.Now().UTC()
	}
	r.store.imgs[img.ID] = *img
	return nil
}

func (r memEventImgRepo) ListByEventID(_ context.Context, eventID uuid.UUID) ([]models.EventImage, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	out := make([]models.EventImage, 0)
	for _, img := range r.store.imgs {
		if img.EventID == eventID {
			out = append(out, img)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsPrimary != out[j].IsPrimary {
			return out[i].IsPrimary
		}
		return out[i].UploadedAt.Before(out[j].UploadedAt)
	})
	return out, nil
}

func (r memEventImgRepo) CountByEventID(_ context.Context, eventID uuid.UUID) (int64, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	var c int64
	for _, img := range r.store.imgs {
		if img.EventID == eventID {
			c++
		}
	}
	return c, nil
}

func (r memEventImgRepo) GetByIDAndEventID(_ context.Context, id, eventID uuid.UUID) (*models.EventImage, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	img, ok := r.store.imgs[id]
	if !ok || img.EventID != eventID {
		return nil, domain.ErrNotFound
	}
	cp := img
	return &cp, nil
}

func (r memEventImgRepo) SetPrimary(_ context.Context, eventID, imageID uuid.UUID) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	target, ok := r.store.imgs[imageID]
	if !ok || target.EventID != eventID {
		return domain.ErrNotFound
	}
	for id, img := range r.store.imgs {
		if img.EventID == eventID {
			img.IsPrimary = (id == imageID)
			r.store.imgs[id] = img
		}
	}
	return nil
}

func (r memEventImgRepo) DeleteByIDAndEventID(_ context.Context, id, eventID uuid.UUID) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	img, ok := r.store.imgs[id]
	if !ok || img.EventID != eventID {
		return domain.ErrNotFound
	}
	delete(r.store.imgs, id)
	return nil
}

type memTicketCatRepo struct{ store *memEventStore }

func (r memTicketCatRepo) Create(_ context.Context, c *models.TicketCategory) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, existing := range r.store.cats {
		if existing.EventID == c.EventID && existing.Name == c.Name {
			return domain.NewError(domain.ErrConflict, "DUPLICATE_TICKET_CATEGORY", "Duplicate category", nil)
		}
	}
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	now := time.Now().UTC()
	c.CreatedAt = now
	c.UpdatedAt = now
	r.store.cats[c.ID] = *c
	return nil
}

func (r memTicketCatRepo) ListByEventID(_ context.Context, eventID uuid.UUID, includeInactive bool) ([]models.TicketCategory, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	out := make([]models.TicketCategory, 0)
	for _, c := range r.store.cats {
		if c.EventID != eventID {
			continue
		}
		if !includeInactive && !c.IsActive {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (r memTicketCatRepo) CountActiveByEventID(_ context.Context, eventID uuid.UUID) (int64, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	var count int64
	for _, c := range r.store.cats {
		if c.EventID == eventID && c.IsActive {
			count++
		}
	}
	return count, nil
}

func (r memTicketCatRepo) GetByIDAndEventID(_ context.Context, id, eventID uuid.UUID) (*models.TicketCategory, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	c, ok := r.store.cats[id]
	if !ok || c.EventID != eventID {
		return nil, domain.ErrNotFound
	}
	cp := c
	return &cp, nil
}

func (r memTicketCatRepo) GetByIDAndEventIDForUpdate(ctx context.Context, id, eventID uuid.UUID) (*models.TicketCategory, error) {
	return r.GetByIDAndEventID(ctx, id, eventID)
}

func (r memTicketCatRepo) Update(_ context.Context, c *models.TicketCategory) (*models.TicketCategory, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if _, ok := r.store.cats[c.ID]; !ok {
		return nil, domain.ErrNotFound
	}
	c.UpdatedAt = time.Now().UTC()
	r.store.cats[c.ID] = *c
	cp := *c
	return &cp, nil
}

func (r memTicketCatRepo) SumAllocatedByEventID(_ context.Context, eventID uuid.UUID) (int64, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	var sum int64
	for _, c := range r.store.cats {
		if c.EventID == eventID {
			sum += int64(c.TotalQuantity)
		}
	}
	return sum, nil
}

func (r memTicketCatRepo) HasHistoricalReferences(_ context.Context, categoryID uuid.UUID) (bool, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	return r.store.historicalRefs[categoryID], nil
}

func (r memTicketCatRepo) DeleteByIDAndEventID(_ context.Context, id, eventID uuid.UUID) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	c, ok := r.store.cats[id]
	if !ok || c.EventID != eventID {
		return domain.ErrNotFound
	}
	delete(r.store.cats, id)
	return nil
}

type evMemNotifRepo struct{ store *memEventStore }

func (r evMemNotifRepo) Create(_ context.Context, n *models.Notification) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	r.store.notifs = append(r.store.notifs, *n)
	return nil
}

func (r evMemNotifRepo) ListByUserID(_ context.Context, _ uuid.UUID, _ repositories.NotificationListFilter) ([]models.Notification, int64, error) {
	return nil, 0, nil
}

func (r evMemNotifRepo) CountUnreadByUserID(_ context.Context, _ uuid.UUID) (int64, error) {
	return 0, nil
}

func (r evMemNotifRepo) GetByIDAndUserID(_ context.Context, _, _ uuid.UUID) (*models.Notification, error) {
	return nil, domain.ErrNotFound
}

func (r evMemNotifRepo) MarkReadByID(_ context.Context, _, _ uuid.UUID) (*models.Notification, error) {
	return nil, domain.ErrNotFound
}

type evMemAuditRepo struct{ store *memEventStore }

func (r evMemAuditRepo) Create(_ context.Context, entry *models.AuditLog) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	r.store.audits = append(r.store.audits, *entry)
	return nil
}

func setupEventServiceFixture(t *testing.T) (*EventService, *evMemUserRepo, *evMemOrganizerRepo, *memEventStore) {
	t.Helper()
	users := newMemUserRepo()
	orgs := newMemOrganizerRepo()
	store := newMemEventStore()

	svc, err := NewEventService(
		evStubTxManager{},
		users,
		orgs,
		store,
		memEventDocRepo{store: store},
		memEventImgRepo{store: store},
		memTicketCatRepo{store: store},
		evMemNotifRepo{store: store},
		evMemAuditRepo{store: store},
		store,
		"ETB",
	)
	require.NoError(t, err)
	return svc, users, orgs, store
}

func TestEventService_LifecycleCapacityAndLocks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, users, orgs, store := setupEventServiceFixture(t)

	pendingUser := &models.User{
		ID:       uuid.New(),
		FullName: "Pending Org",
		Email:    "pending@crowdline.et",
		Role:     models.RoleOrganizer,
		IsActive: true,
	}
	require.NoError(t, users.Create(ctx, pendingUser))
	require.NoError(t, orgs.CreateProfile(ctx, &models.OrganizerProfile{
		ID:               uuid.New(),
		UserID:           pendingUser.ID,
		OrganizationName: "Pending PLC",
		ContactEmail:     "pending@crowdline.et",
		ContactPhone:     "+251911000001",
		ApprovalStatus:   models.ApprovalStatusPending,
	}))

	// 1. BR-01: Unapproved organizer cannot create events
	_, err := svc.CreateEvent(ctx, pendingUser.ID, dto.CreateEventRequest{
		Name:        "Blocked Event",
		Category:    models.EventCategoryConcert,
		Description: "Should fail because organizer is still pending approval.",
		StartDate:   time.Now().UTC().Add(24 * time.Hour),
		Location:    "Addis Ababa",
		Capacity:    100,
	}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrForbidden)

	// 2. Approved organizer creates DRAFT event
	approvedUser := &models.User{
		ID:       uuid.New(),
		FullName: "Approved Org",
		Email:    "approved@crowdline.et",
		Role:     models.RoleOrganizer,
		IsActive: true,
	}
	require.NoError(t, users.Create(ctx, approvedUser))
	approvedOrg := &models.OrganizerProfile{
		ID:               uuid.New(),
		UserID:           approvedUser.ID,
		OrganizationName: "Approved PLC",
		ContactEmail:     "approved@crowdline.et",
		ContactPhone:     "+251911000002",
		ApprovalStatus:   models.ApprovalStatusApproved,
	}
	require.NoError(t, orgs.CreateProfile(ctx, approvedOrg))

	created, err := svc.CreateEvent(ctx, approvedUser.ID, dto.CreateEventRequest{
		Name:        "Meskel Square Concert",
		Category:    models.EventCategoryConcert,
		Description: "Full outdoor concert with live orchestra and food stalls.",
		StartDate:   time.Now().UTC().Add(72 * time.Hour),
		Location:    "Meskel Square, Addis Ababa",
		Capacity:    100,
	}, "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, models.EventStatusDraft, created.Status)

	// 3. Submit fails with 422 ErrSemanticRule when missing active category and legal document
	_, err = svc.SubmitEventForReview(ctx, approvedUser.ID, created.ID, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrSemanticRule)

	// 4. Add VIP (60) + General (40) = 100; extra 1 fails with 409 BR-03 capacity exceeded
	vip, err := svc.CreateTicketCategory(ctx, approvedUser.ID, created.ID, dto.CreateTicketCategoryRequest{
		Name:          "VIP",
		Description:   "VIP front stage lounge",
		Price:         &dto.DecimalAmount{Cents: 200000},
		TotalQuantity: 60,
	}, "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, "2000.00", vip.Price)
	require.Equal(t, "ETB", vip.Currency)

	_, err = svc.CreateTicketCategory(ctx, approvedUser.ID, created.ID, dto.CreateTicketCategoryRequest{
		Name:          "General",
		Description:   "General admission",
		Price:         &dto.DecimalAmount{Cents: 50000},
		TotalQuantity: 40,
	}, "127.0.0.1")
	require.NoError(t, err)

	_, err = svc.CreateTicketCategory(ctx, approvedUser.ID, created.ID, dto.CreateTicketCategoryRequest{
		Name:          "Overflow",
		Description:   "Exceeds event capacity",
		Price:         &dto.DecimalAmount{Cents: 30000},
		TotalQuantity: 1,
	}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrConflict)

	// Attach legal permit document and submit -> PENDING_REVIEW
	require.NoError(t, memEventDocRepo{store: store}.Create(ctx, &models.EventDocument{
		EventID:      created.ID,
		DocumentType: "Event Permit",
		FileName:     "permit.pdf",
		StorageKey:   "events/permit.pdf",
		MimeType:     "application/pdf",
		FileSize:     1024,
	}))

	submitted, err := svc.SubmitEventForReview(ctx, approvedUser.ID, created.ID, "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, models.EventStatusPendingReview, submitted.Status)

	// 5. PENDING_REVIEW locks metadata & category updates
	newName := "Attempted Edit"
	_, err = svc.UpdateEvent(ctx, approvedUser.ID, created.ID, dto.UpdateEventRequest{Name: &newName}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrInvalidStateTransition)

	// 6. Simulate APPROVED event with active sales -> DEC-19 locks core fields & category price, DEC-31 forces soft-deactivation
	store.mu.Lock()
	ev := store.events[created.ID]
	ev.Status = models.EventStatusApproved
	store.events[created.ID] = ev
	cat := store.cats[vip.ID]
	cat.SoldQuantity = 5
	store.cats[vip.ID] = cat
	store.mu.Unlock()

	_, err = svc.UpdateEvent(ctx, approvedUser.ID, created.ID, dto.UpdateEventRequest{Name: &newName}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrConflict)

	newDesc := "Updated event description remains permitted after sales begin."
	descUpdated, err := svc.UpdateEvent(ctx, approvedUser.ID, created.ID, dto.UpdateEventRequest{Description: &newDesc}, "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, newDesc, descUpdated.Description)

	_, err = svc.UpdateTicketCategory(ctx, approvedUser.ID, created.ID, vip.ID, dto.UpdateTicketCategoryRequest{
		Price: &dto.DecimalAmount{Cents: 250000},
	}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrConflict)

	err = svc.DeleteTicketCategory(ctx, approvedUser.ID, created.ID, vip.ID, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrConflict)

	deactivated := false
	softOff, err := svc.UpdateTicketCategory(ctx, approvedUser.ID, created.ID, vip.ID, dto.UpdateTicketCategoryRequest{
		IsActive: &deactivated,
	}, "127.0.0.1")
	require.NoError(t, err)
	require.False(t, softOff.IsActive)

	// 7. End-date validation & clear_end_date on DRAFT event
	badEnd := time.Now().UTC().Add(1 * time.Hour)
	_, err = svc.CreateEvent(ctx, approvedUser.ID, dto.CreateEventRequest{
		Name:        "Invalid Range Event",
		Category:    models.EventCategoryConcert,
		Description: "End date precedes start date and must fail validation.",
		StartDate:   time.Now().UTC().Add(24 * time.Hour),
		EndDate:     &badEnd,
		Location:    "Addis Ababa",
		Capacity:    50,
	}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrValidation)

	validStart := time.Now().UTC().Add(48 * time.Hour)
	validEnd := validStart.Add(6 * time.Hour)
	draftWithEnd, err := svc.CreateEvent(ctx, approvedUser.ID, dto.CreateEventRequest{
		Name:        "Dated Event",
		Category:    models.EventCategoryConference,
		Description: "Event with optional end date that can be updated and cleared.",
		StartDate:   validStart,
		EndDate:     &validEnd,
		Location:    "Skylight Hotel",
		Capacity:    80,
	}, "127.0.0.1")
	require.NoError(t, err)
	require.NotNil(t, draftWithEnd.EndDate)

	tooEarlyEnd := validStart.Add(-1 * time.Hour)
	_, err = svc.UpdateEvent(ctx, approvedUser.ID, draftWithEnd.ID, dto.UpdateEventRequest{
		EndDate: &tooEarlyEnd,
	}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrValidation)

	clearedEnd, err := svc.UpdateEvent(ctx, approvedUser.ID, draftWithEnd.ID, dto.UpdateEventRequest{
		ClearEndDate: true,
	}, "127.0.0.1")
	require.NoError(t, err)
	require.Nil(t, clearedEnd.EndDate)

	// 8. SUSPENDED event with sales still locks core fields and category price (DEC-19)
	store.mu.Lock()
	suspEv := store.events[created.ID]
	suspEv.Status = models.EventStatusSuspended
	store.events[created.ID] = suspEv
	store.mu.Unlock()

	_, err = svc.UpdateEvent(ctx, approvedUser.ID, created.ID, dto.UpdateEventRequest{Name: &newName}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrConflict)

	_, err = svc.UpdateTicketCategory(ctx, approvedUser.ID, created.ID, vip.ID, dto.UpdateTicketCategoryRequest{
		Price: &dto.DecimalAmount{Cents: 260000},
	}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrConflict)

	// 9. Terminal REJECTED event locks all metadata & category mutations
	store.mu.Lock()
	rejEv := store.events[created.ID]
	rejEv.Status = models.EventStatusRejected
	store.events[created.ID] = rejEv
	store.mu.Unlock()

	_, err = svc.UpdateEvent(ctx, approvedUser.ID, created.ID, dto.UpdateEventRequest{Description: &newDesc}, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrInvalidStateTransition)
	err = svc.DeleteTicketCategory(ctx, approvedUser.ID, created.ID, vip.ID, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrInvalidStateTransition)
}

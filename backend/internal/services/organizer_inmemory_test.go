package services

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type p4TxCtxKey struct{}

type p4MemState struct {
	users         map[uuid.UUID]models.User
	organizers    map[uuid.UUID]models.OrganizerProfile
	organizerDocs map[uuid.UUID]models.OrganizerDocument
	notifications map[uuid.UUID]models.Notification
	audits        []models.AuditLog
}

// p4MemStore provides isolated, snapshot-rollback transactional storage for Phase 4 service tests.
// Failure injection flags live outside p4MemState so rollback never re-arms consumed faults.
type p4MemStore struct {
	txMu          sync.Mutex
	mu            sync.Mutex
	now           func() time.Time
	state         p4MemState
	failNextDoc   bool
	failNextAudit bool
	failNextNotif bool
}

func newP4MemStore() *p4MemStore {
	return &p4MemStore{
		now: time.Now,
		state: p4MemState{
			users:         make(map[uuid.UUID]models.User),
			organizers:    make(map[uuid.UUID]models.OrganizerProfile),
			organizerDocs: make(map[uuid.UUID]models.OrganizerDocument),
			notifications: make(map[uuid.UUID]models.Notification),
			audits:        make([]models.AuditLog, 0),
		},
	}
}

func (s *p4MemStore) setUserActive(id uuid.UUID, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.state.users[id]; ok {
		u.IsActive = active
		s.state.users[id] = u
	}
}

func (s *p4MemStore) cloneStateLocked() p4MemState {
	usersCopy := make(map[uuid.UUID]models.User, len(s.state.users))
	for k, v := range s.state.users {
		usersCopy[k] = v
	}
	organizersCopy := make(map[uuid.UUID]models.OrganizerProfile, len(s.state.organizers))
	for k, v := range s.state.organizers {
		organizersCopy[k] = cloneP4Organizer(v)
	}
	docsCopy := make(map[uuid.UUID]models.OrganizerDocument, len(s.state.organizerDocs))
	for k, v := range s.state.organizerDocs {
		docsCopy[k] = v
	}
	notifsCopy := make(map[uuid.UUID]models.Notification, len(s.state.notifications))
	for k, v := range s.state.notifications {
		notifsCopy[k] = v
	}
	auditsCopy := make([]models.AuditLog, len(s.state.audits))
	copy(auditsCopy, s.state.audits)

	return p4MemState{
		users:         usersCopy,
		organizers:    organizersCopy,
		organizerDocs: docsCopy,
		notifications: notifsCopy,
		audits:        auditsCopy,
	}
}

func cloneP4Organizer(p models.OrganizerProfile) models.OrganizerProfile {
	cp := p
	if p.OrganizationType != nil {
		v := *p.OrganizationType
		cp.OrganizationType = &v
	}
	if p.RegistrationNumber != nil {
		v := *p.RegistrationNumber
		cp.RegistrationNumber = &v
	}
	if p.Address != nil {
		v := *p.Address
		cp.Address = &v
	}
	if p.RejectionReason != nil {
		v := *p.RejectionReason
		cp.RejectionReason = &v
	}
	if p.ReviewedBy != nil {
		v := *p.ReviewedBy
		cp.ReviewedBy = &v
	}
	if p.ReviewedAt != nil {
		v := *p.ReviewedAt
		cp.ReviewedAt = &v
	}
	return cp
}

type p4TxManager struct {
	store *p4MemStore
}

func (m *p4TxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx.Value(p4TxCtxKey{}) != nil {
		return fn(ctx)
	}

	m.store.txMu.Lock()
	defer m.store.txMu.Unlock()

	m.store.mu.Lock()
	snapshot := m.store.cloneStateLocked()
	m.store.mu.Unlock()

	txCtx := context.WithValue(ctx, p4TxCtxKey{}, true)
	err := fn(txCtx)
	if err != nil {
		m.store.mu.Lock()
		m.store.state = snapshot
		m.store.mu.Unlock()
		return err
	}
	return nil
}

type p4UserRepo struct {
	store *p4MemStore
}

func (r *p4UserRepo) Create(_ context.Context, user *models.User) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	r.store.state.users[user.ID] = *user
	return nil
}

func (r *p4UserRepo) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := u
	return &cp, nil
}

func (r *p4UserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return r.GetByID(ctx, id)
}

func (r *p4UserRepo) GetByEmail(_ context.Context, email string) (*models.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, u := range r.store.state.users {
		if u.Email == email {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *p4UserRepo) UpdateProfile(_ context.Context, id uuid.UUID, fullName string, phone *string) (*models.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.FullName = fullName
	u.Phone = phone
	r.store.state.users[id] = u
	cp := u
	return &cp, nil
}

func (r *p4UserRepo) UpdatePasswordAndBumpTokenVersion(_ context.Context, id uuid.UUID, passwordHash string) (*models.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.PasswordHash = passwordHash
	u.TokenVersion++
	r.store.state.users[id] = u
	cp := u
	return &cp, nil
}

func (r *p4UserRepo) UpdateStatus(_ context.Context, id uuid.UUID, isActive bool, bumpTokenVersion bool) (*models.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.IsActive = isActive
	if bumpTokenVersion {
		u.TokenVersion++
	}
	r.store.state.users[id] = u
	cp := u
	return &cp, nil
}

func (r *p4UserRepo) List(_ context.Context, _ repositories.UserListFilter) ([]models.User, int64, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	out := make([]models.User, 0, len(r.store.state.users))
	for _, u := range r.store.state.users {
		out = append(out, u)
	}
	return out, int64(len(out)), nil
}

type p4AuditRepo struct {
	store *p4MemStore
}

func (r *p4AuditRepo) Create(_ context.Context, entry *models.AuditLog) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.failNextAudit {
		r.store.failNextAudit = false
		return fmt.Errorf("simulated database failure inserting audit log")
	}

	cp := *entry
	if cp.ID == uuid.Nil {
		cp.ID = uuid.New()
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = r.store.now().UTC()
	}
	r.store.state.audits = append(r.store.state.audits, cp)
	return nil
}

type p4OrganizerRepo struct {
	store *p4MemStore
}

func (r *p4OrganizerRepo) CreateProfile(_ context.Context, profile *models.OrganizerProfile) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, existing := range r.store.state.organizers {
		if existing.UserID == profile.UserID {
			return domain.NewError(domain.ErrConflict, "ORGANIZER_PROFILE_EXISTS", "An organizer profile already exists for this user", nil)
		}
	}

	now := r.store.now().UTC()
	if profile.ID == uuid.Nil {
		profile.ID = uuid.New()
	}
	if profile.CreatedAt.IsZero() {
		profile.CreatedAt = now
	}
	profile.UpdatedAt = now
	r.store.state.organizers[profile.ID] = cloneP4Organizer(*profile)
	return nil
}

func (r *p4OrganizerRepo) GetByUserID(_ context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, p := range r.store.state.organizers {
		if p.UserID == userID {
			cp := cloneP4Organizer(p)
			return &cp, nil
		}
	}
	return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_PROFILE_NOT_FOUND", "Organizer profile not found", nil)
}

func (r *p4OrganizerRepo) GetByUserIDForUpdate(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByUserID(ctx, userID)
}

func (r *p4OrganizerRepo) GetByID(_ context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	p, ok := r.store.state.organizers[id]
	if !ok {
		return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_NOT_FOUND", "Organizer profile not found", nil)
	}
	cp := cloneP4Organizer(p)
	return &cp, nil
}

func (r *p4OrganizerRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	return r.GetByID(ctx, id)
}

func (r *p4OrganizerRepo) GetAdminDetailByID(_ context.Context, id uuid.UUID) (*repositories.OrganizerListRecord, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	p, ok := r.store.state.organizers[id]
	if !ok {
		return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_NOT_FOUND", "Organizer profile not found", nil)
	}

	var docCount int64
	for _, d := range r.store.state.organizerDocs {
		if d.OrganizerID == id {
			docCount++
		}
	}

	rec := &repositories.OrganizerListRecord{
		Profile:       cloneP4Organizer(p),
		DocumentCount: docCount,
	}
	if owner, hasOwner := r.store.state.users[p.UserID]; hasOwner {
		rec.OwnerID = owner.ID
		rec.OwnerFullName = owner.FullName
		rec.OwnerEmail = owner.Email
	}
	return rec, nil
}

func (r *p4OrganizerRepo) UpdateProfile(_ context.Context, profile *models.OrganizerProfile) (*models.OrganizerProfile, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if _, ok := r.store.state.organizers[profile.ID]; !ok {
		return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_PROFILE_NOT_FOUND", "Organizer profile not found", nil)
	}

	cp := cloneP4Organizer(*profile)
	cp.UpdatedAt = r.store.now().UTC()
	r.store.state.organizers[cp.ID] = cp
	ret := cloneP4Organizer(cp)
	return &ret, nil
}

func (r *p4OrganizerRepo) UpdateApprovalStatus(
	_ context.Context,
	id uuid.UUID,
	status models.ApprovalStatus,
	rejectionReason *string,
	reviewedBy uuid.UUID,
	reviewedAt time.Time,
) (*models.OrganizerProfile, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	p, ok := r.store.state.organizers[id]
	if !ok {
		return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_NOT_FOUND", "Organizer profile not found", nil)
	}
	if p.ApprovalStatus != models.ApprovalStatusPending {
		return nil, domain.NewError(domain.ErrInvalidStateTransition, "INVALID_STATE_TRANSITION", "Organizer application is not in PENDING status", nil)
	}

	p.ApprovalStatus = status
	p.RejectionReason = rejectionReason
	p.ReviewedBy = &reviewedBy
	ts := reviewedAt.UTC()
	p.ReviewedAt = &ts
	p.UpdatedAt = r.store.now().UTC()

	r.store.state.organizers[id] = cloneP4Organizer(p)
	ret := cloneP4Organizer(p)
	return &ret, nil
}

func (r *p4OrganizerRepo) List(_ context.Context, filter repositories.OrganizerListFilter) ([]repositories.OrganizerListRecord, int64, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	var matched []repositories.OrganizerListRecord
	for _, p := range r.store.state.organizers {
		if filter.Status != nil && p.ApprovalStatus != *filter.Status {
			continue
		}
		owner := r.store.state.users[p.UserID]
		if q != "" {
			reg := ""
			if p.RegistrationNumber != nil {
				reg = *p.RegistrationNumber
			}
			haystack := strings.ToLower(p.OrganizationName + " " + p.ContactEmail + " " + reg + " " + owner.FullName + " " + owner.Email)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		var docCount int64
		for _, d := range r.store.state.organizerDocs {
			if d.OrganizerID == p.ID {
				docCount++
			}
		}
		matched = append(matched, repositories.OrganizerListRecord{
			Profile:       cloneP4Organizer(p),
			DocumentCount: docCount,
			OwnerID:       owner.ID,
			OwnerFullName: owner.FullName,
			OwnerEmail:    owner.Email,
		})
	}

	sort.Slice(matched, func(i, j int) bool {
		pi := matched[i].Profile.ApprovalStatus == models.ApprovalStatusPending
		pj := matched[j].Profile.ApprovalStatus == models.ApprovalStatusPending
		if pi != pj {
			return pi
		}
		return matched[i].Profile.CreatedAt.After(matched[j].Profile.CreatedAt)
	})

	total := int64(len(matched))
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	}
	start := (page - 1) * limit
	if start >= len(matched) {
		return []repositories.OrganizerListRecord{}, total, nil
	}
	end := start + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

type p4OrganizerDocRepo struct {
	store *p4MemStore
}

func (r *p4OrganizerDocRepo) Create(_ context.Context, doc *models.OrganizerDocument) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.failNextDoc {
		r.store.failNextDoc = false
		return fmt.Errorf("simulated database failure inserting organizer document")
	}

	for _, existing := range r.store.state.organizerDocs {
		if existing.StorageKey == doc.StorageKey {
			return domain.NewError(domain.ErrConflict, "STORAGE_KEY_CONFLICT", "Document storage key already exists", nil)
		}
	}

	if doc.ID == uuid.Nil {
		doc.ID = uuid.New()
	}
	if doc.UploadedAt.IsZero() {
		doc.UploadedAt = r.store.now().UTC()
	}
	r.store.state.organizerDocs[doc.ID] = *doc
	return nil
}

func (r *p4OrganizerDocRepo) ListByOrganizerID(_ context.Context, organizerID uuid.UUID) ([]models.OrganizerDocument, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	var out []models.OrganizerDocument
	for _, d := range r.store.state.organizerDocs {
		if d.OrganizerID == organizerID {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UploadedAt.After(out[j].UploadedAt)
	})
	return out, nil
}

func (r *p4OrganizerDocRepo) GetByIDAndOrganizerID(_ context.Context, id, organizerID uuid.UUID) (*models.OrganizerDocument, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	d, ok := r.store.state.organizerDocs[id]
	if !ok || d.OrganizerID != organizerID {
		return nil, domain.NewError(domain.ErrNotFound, "DOCUMENT_NOT_FOUND", "Organizer document not found", nil)
	}
	cp := d
	return &cp, nil
}

func (r *p4OrganizerDocRepo) DeleteByIDAndOrganizerID(_ context.Context, id, organizerID uuid.UUID) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	d, ok := r.store.state.organizerDocs[id]
	if !ok || d.OrganizerID != organizerID {
		return domain.NewError(domain.ErrNotFound, "DOCUMENT_NOT_FOUND", "Organizer document not found", nil)
	}
	delete(r.store.state.organizerDocs, id)
	return nil
}

type p4NotificationRepo struct {
	store *p4MemStore
}

func (r *p4NotificationRepo) Create(_ context.Context, n *models.Notification) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.failNextNotif {
		r.store.failNextNotif = false
		return fmt.Errorf("simulated database failure inserting notification")
	}

	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = r.store.now().UTC()
	}
	r.store.state.notifications[n.ID] = *n
	return nil
}

func (r *p4NotificationRepo) ListByUserID(_ context.Context, userID uuid.UUID, filter repositories.NotificationListFilter) ([]models.Notification, int64, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	var matched []models.Notification
	for _, n := range r.store.state.notifications {
		if n.UserID != userID {
			continue
		}
		if filter.IsRead != nil && n.IsRead != *filter.IsRead {
			continue
		}
		matched = append(matched, n)
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	total := int64(len(matched))
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	}
	start := (page - 1) * limit
	if start >= len(matched) {
		return []models.Notification{}, total, nil
	}
	end := start + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *p4NotificationRepo) CountUnreadByUserID(_ context.Context, userID uuid.UUID) (int64, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	var count int64
	for _, n := range r.store.state.notifications {
		if n.UserID == userID && !n.IsRead {
			count++
		}
	}
	return count, nil
}

func (r *p4NotificationRepo) GetByIDAndUserID(_ context.Context, id, userID uuid.UUID) (*models.Notification, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	n, ok := r.store.state.notifications[id]
	if !ok || n.UserID != userID {
		return nil, domain.NewError(domain.ErrNotFound, "NOTIFICATION_NOT_FOUND", "Notification not found", nil)
	}
	cp := n
	return &cp, nil
}

func (r *p4NotificationRepo) MarkReadByID(_ context.Context, id, userID uuid.UUID) (*models.Notification, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	n, ok := r.store.state.notifications[id]
	if !ok {
		return nil, domain.NewError(domain.ErrNotFound, "NOTIFICATION_NOT_FOUND", "Notification not found", nil)
	}
	if n.UserID != userID {
		return nil, domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You do not have permission to modify this notification", nil)
	}
	n.IsRead = true
	r.store.state.notifications[id] = n
	cp := n
	return &cp, nil
}

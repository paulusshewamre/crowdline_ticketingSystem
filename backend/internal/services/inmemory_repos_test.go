package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type memTxContextKey struct{}

type memState struct {
	users  map[uuid.UUID]models.User
	tokens map[uuid.UUID]models.RefreshToken
	audits []models.AuditLog
}

// memStore holds in-memory entities for DB-free unit tests.
// Lock order invariant: txMu (transaction serialization) -> mu (state access).
// Repository methods only lock mu, never txMu, preventing deadlocks and re-entrancy.
type memStore struct {
	txMu  sync.Mutex
	mu    sync.Mutex
	now   func() time.Time
	state memState
}

func newMemStore() *memStore {
	return &memStore{
		now: time.Now,
		state: memState{
			users:  make(map[uuid.UUID]models.User),
			tokens: make(map[uuid.UUID]models.RefreshToken),
			audits: make([]models.AuditLog, 0),
		},
	}
}

func (s *memStore) currentTime() time.Time {
	s.mu.Lock()
	nowFn := s.now
	s.mu.Unlock()
	if nowFn == nil {
		return time.Now().UTC()
	}
	return nowFn().UTC()
}

func (s *memStore) setNow(fn func() time.Time) {
	s.mu.Lock()
	s.now = fn
	s.mu.Unlock()
}

func (s *memStore) cloneStateLocked() memState {
	usersCopy := make(map[uuid.UUID]models.User, len(s.state.users))
	for k, v := range s.state.users {
		usersCopy[k] = cloneUser(v)
	}
	tokensCopy := make(map[uuid.UUID]models.RefreshToken, len(s.state.tokens))
	for k, v := range s.state.tokens {
		tokensCopy[k] = cloneToken(v)
	}
	auditsCopy := make([]models.AuditLog, len(s.state.audits))
	for i, a := range s.state.audits {
		auditsCopy[i] = cloneAudit(a)
	}
	return memState{
		users:  usersCopy,
		tokens: tokensCopy,
		audits: auditsCopy,
	}
}

func (s *memStore) getUser(id uuid.UUID) (models.User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.state.users[id]
	if !ok {
		return models.User{}, false
	}
	return cloneUser(u), true
}

func (s *memStore) setUserActive(id uuid.UUID, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if u, ok := s.state.users[id]; ok {
		u.IsActive = active
		s.state.users[id] = cloneUser(u)
	}
}

func (s *memStore) getToken(id uuid.UUID) (models.RefreshToken, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tok, ok := s.state.tokens[id]
	if !ok {
		return models.RefreshToken{}, false
	}
	return cloneToken(tok), true
}

func (s *memStore) tokensByUser(userID uuid.UUID) []models.RefreshToken {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]models.RefreshToken, 0)
	for _, tok := range s.state.tokens {
		if tok.UserID == userID {
			out = append(out, cloneToken(tok))
		}
	}
	return out
}

func (s *memStore) tokensByFamily(familyID uuid.UUID) []models.RefreshToken {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]models.RefreshToken, 0)
	for _, tok := range s.state.tokens {
		if tok.FamilyID == familyID {
			out = append(out, cloneToken(tok))
		}
	}
	return out
}

func (s *memStore) audits() []models.AuditLog {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]models.AuditLog, len(s.state.audits))
	for i, a := range s.state.audits {
		out[i] = cloneAudit(a)
	}
	return out
}

func (s *memStore) auditActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	actions := make([]string, 0, len(s.state.audits))
	for _, a := range s.state.audits {
		actions = append(actions, a.Action)
	}
	return actions
}

// memTxManager is an in-memory repositories.TransactionManager for unit tests.
// Top-level transactions are serialized under txMu so a rollback never overwrites
// another transaction's committed changes, and panics restore the snapshot before
// releasing txMu.
//
// Limitation: this fake does NOT replicate PostgreSQL MVCC snapshots, READ COMMITTED
// visibility rules, or row-level FOR UPDATE contention. Concurrent database locking
// behavior is verified in PostgreSQL integration tests (internal/repositories & tests/).
type memTxManager struct {
	store *memStore
}

func (m *memTxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if fn == nil {
		return fmt.Errorf("transaction callback cannot be nil")
	}
	if ctx == nil {
		return fmt.Errorf("transaction context cannot be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// Reuse ambient transaction context to avoid txMu re-entrancy on nested calls.
	if activeStore, ok := ctx.Value(memTxContextKey{}).(*memStore); ok && activeStore == m.store {
		return fn(ctx)
	}

	m.store.txMu.Lock()
	defer m.store.txMu.Unlock()

	m.store.mu.Lock()
	snapshot := m.store.cloneStateLocked()
	m.store.mu.Unlock()

	committed := false
	defer func() {
		if !committed {
			m.store.mu.Lock()
			m.store.state = snapshot
			m.store.mu.Unlock()
		}
	}()

	txCtx := context.WithValue(ctx, memTxContextKey{}, m.store)
	if err := fn(txCtx); err != nil {
		return err
	}

	committed = true
	return nil
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

type memUserRepo struct {
	store *memStore
}

func (r *memUserRepo) Create(ctx context.Context, user *models.User) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("user cannot be nil")
	}

	now := r.store.currentTime()

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	email := strings.ToLower(strings.TrimSpace(user.Email))
	for _, existing := range r.store.state.users {
		if strings.ToLower(existing.Email) == email {
			return domain.NewError(domain.ErrConflict, "EMAIL_ALREADY_EXISTS", "A user with this email already exists", nil)
		}
	}

	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	user.Email = email
	if user.CreatedAt.IsZero() {
		user.CreatedAt = now
	}
	if user.UpdatedAt.IsZero() {
		user.UpdatedAt = now
	}
	r.store.state.users[user.ID] = cloneUser(*user)
	return nil
}

func (r *memUserRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := cloneUser(u)
	return &cp, nil
}

// GetByIDForUpdate delegates to GetByID in the in-memory fake.
// Limitation: this does NOT acquire a PostgreSQL FOR UPDATE row lock; row-lock
// concurrency is verified by PostgreSQL integration tests.
func (r *memUserRepo) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return r.GetByID(ctx, id)
}

func (r *memUserRepo) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	normalized := strings.ToLower(strings.TrimSpace(email))
	for _, u := range r.store.state.users {
		if strings.ToLower(u.Email) == normalized {
			cp := cloneUser(u)
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *memUserRepo) UpdateProfile(ctx context.Context, id uuid.UUID, fullName string, phone *string) (*models.User, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}

	now := r.store.currentTime()

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.FullName = fullName
	if phone != nil {
		p := *phone
		u.Phone = &p
	} else {
		u.Phone = nil
	}
	u.UpdatedAt = now
	r.store.state.users[id] = cloneUser(u)
	cp := cloneUser(u)
	return &cp, nil
}

func (r *memUserRepo) UpdatePasswordAndBumpTokenVersion(ctx context.Context, id uuid.UUID, passwordHash string) (*models.User, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}

	now := r.store.currentTime()

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	u, ok := r.store.state.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.PasswordHash = passwordHash
	u.TokenVersion++
	u.UpdatedAt = now
	r.store.state.users[id] = cloneUser(u)
	cp := cloneUser(u)
	return &cp, nil
}

func (r *memUserRepo) UpdateStatus(ctx context.Context, id uuid.UUID, isActive bool, bumpTokenVersion bool) (*models.User, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}

	now := r.store.currentTime()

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
	u.UpdatedAt = now
	r.store.state.users[id] = cloneUser(u)
	cp := cloneUser(u)
	return &cp, nil
}

func (r *memUserRepo) List(ctx context.Context, filter repositories.UserListFilter) ([]models.User, int64, error) {
	if err := checkContext(ctx); err != nil {
		return nil, 0, err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]models.User, 0)
	for _, u := range r.store.state.users {
		if filter.Role != nil && *filter.Role != "" && u.Role != *filter.Role {
			continue
		}
		if filter.IsActive != nil && u.IsActive != *filter.IsActive {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(u.FullName), q) && !strings.Contains(strings.ToLower(u.Email), q) {
			continue
		}
		matched = append(matched, cloneUser(u))
	}

	// Match production ordering: created_at DESC, id ASC.
	sort.Slice(matched, func(i, j int) bool {
		if !matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].CreatedAt.After(matched[j].CreatedAt)
		}
		return matched[i].ID.String() < matched[j].ID.String()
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
	if limit > 100 {
		limit = 100
	}
	start := (page - 1) * limit
	if start >= len(matched) {
		return []models.User{}, total, nil
	}
	end := start + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

type memRefreshTokenRepo struct {
	store *memStore
}

func (r *memRefreshTokenRepo) Create(ctx context.Context, token *models.RefreshToken) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if token == nil {
		return fmt.Errorf("refresh token cannot be nil")
	}

	now := r.store.currentTime()

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, existing := range r.store.state.tokens {
		if existing.TokenHash == token.TokenHash {
			return domain.NewError(domain.ErrConflict, "REFRESH_TOKEN_CONFLICT", "Refresh token conflict", nil)
		}
	}
	if token.ID == uuid.Nil {
		token.ID = uuid.New()
	}
	if token.CreatedAt.IsZero() {
		token.CreatedAt = now
	}
	r.store.state.tokens[token.ID] = cloneToken(*token)
	return nil
}

func (r *memRefreshTokenRepo) GetByHash(ctx context.Context, tokenHash string) (*models.RefreshToken, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, tok := range r.store.state.tokens {
		if tok.TokenHash == tokenHash {
			cp := cloneToken(tok)
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

// GetByHashForUpdate delegates to GetByHash in the in-memory fake.
// Rotated and revoked records remain retrievable for reuse detection.
// Limitation: this does NOT acquire a PostgreSQL FOR UPDATE row lock; row-lock
// concurrency is verified by TestRefreshTokenConcurrencyForUpdateIntegration.
func (r *memRefreshTokenRepo) GetByHashForUpdate(ctx context.Context, tokenHash string) (*models.RefreshToken, error) {
	return r.GetByHash(ctx, tokenHash)
}

func (r *memRefreshTokenRepo) MarkRotated(ctx context.Context, id uuid.UUID, usedAt time.Time) error {
	if err := checkContext(ctx); err != nil {
		return err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	tok, ok := r.store.state.tokens[id]
	if !ok {
		return domain.ErrConflict
	}
	if tok.UsedAt != nil || tok.RevokedAt != nil {
		return domain.ErrConflict
	}
	reason := models.RevokeReasonRotated
	uAt := usedAt
	rAt := usedAt
	tok.UsedAt = &uAt
	tok.RevokedAt = &rAt
	tok.RevokeReason = &reason
	r.store.state.tokens[id] = cloneToken(tok)
	return nil
}

func (r *memRefreshTokenRepo) RevokeFamily(ctx context.Context, familyID uuid.UUID, reason string, revokedAt time.Time) error {
	if err := checkContext(ctx); err != nil {
		return err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for id, tok := range r.store.state.tokens {
		if tok.FamilyID == familyID && tok.RevokedAt == nil {
			rAt := revokedAt
			rsn := reason
			tok.RevokedAt = &rAt
			tok.RevokeReason = &rsn
			r.store.state.tokens[id] = cloneToken(tok)
		}
	}
	return nil
}

func (r *memRefreshTokenRepo) RevokeAllByUserID(ctx context.Context, userID uuid.UUID, reason string, revokedAt time.Time) error {
	if err := checkContext(ctx); err != nil {
		return err
	}

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for id, tok := range r.store.state.tokens {
		if tok.UserID == userID && tok.RevokedAt == nil {
			rAt := revokedAt
			rsn := reason
			tok.RevokedAt = &rAt
			tok.RevokeReason = &rsn
			r.store.state.tokens[id] = cloneToken(tok)
		}
	}
	return nil
}

type memAuditLogRepo struct {
	store *memStore
}

func (r *memAuditLogRepo) Create(ctx context.Context, entry *models.AuditLog) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if entry == nil {
		return fmt.Errorf("audit log entry cannot be nil")
	}

	if len(entry.Details) == 0 {
		entry.Details = nil
	}
	if entry.IPAddress != nil && strings.TrimSpace(*entry.IPAddress) == "" {
		entry.IPAddress = nil
	}

	now := r.store.currentTime()

	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	r.store.state.audits = append(r.store.state.audits, cloneAudit(*entry))
	return nil
}

func cloneUser(u models.User) models.User {
	if u.Phone != nil {
		p := *u.Phone
		u.Phone = &p
	}
	return u
}

func cloneToken(t models.RefreshToken) models.RefreshToken {
	if t.ParentTokenID != nil {
		pid := *t.ParentTokenID
		t.ParentTokenID = &pid
	}
	if t.UsedAt != nil {
		ua := *t.UsedAt
		t.UsedAt = &ua
	}
	if t.RevokedAt != nil {
		ra := *t.RevokedAt
		t.RevokedAt = &ra
	}
	if t.RevokeReason != nil {
		rr := *t.RevokeReason
		t.RevokeReason = &rr
	}
	return t
}

func cloneAudit(a models.AuditLog) models.AuditLog {
	if a.UserID != nil {
		uid := *a.UserID
		a.UserID = &uid
	}
	if a.EntityID != nil {
		eid := *a.EntityID
		a.EntityID = &eid
	}
	if a.Details != nil {
		d := make([]byte, len(a.Details))
		copy(d, a.Details)
		a.Details = d
	}
	if a.IPAddress != nil {
		ip := *a.IPAddress
		a.IPAddress = &ip
	}
	return a
}

func TestInMemoryTransactionManager(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("commits across users tokens and audit logs", func(t *testing.T) {
		t.Parallel()
		store := newMemStore()
		txMgr := &memTxManager{store: store}
		userRepo := &memUserRepo{store: store}
		tokenRepo := &memRefreshTokenRepo{store: store}
		auditRepo := &memAuditLogRepo{store: store}

		var uid, tid uuid.UUID
		err := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
			u := &models.User{FullName: "Commit User", Email: "commit@crowdline.et", PasswordHash: "h", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1}
			if err := userRepo.Create(txCtx, u); err != nil {
				return err
			}
			uid = u.ID
			tok := &models.RefreshToken{UserID: u.ID, FamilyID: uuid.New(), TokenHash: "commit-hash", ExpiresAt: time.Now().Add(time.Hour)}
			if err := tokenRepo.Create(txCtx, tok); err != nil {
				return err
			}
			tid = tok.ID
			return auditRepo.Create(txCtx, &models.AuditLog{UserID: &u.ID, Action: "TX_COMMIT_TEST", EntityType: "user", EntityID: &u.ID})
		})
		if err != nil {
			t.Fatalf("WithinTransaction failed: %v", err)
		}
		if _, ok := store.getUser(uid); !ok {
			t.Fatal("expected committed user to persist")
		}
		if _, ok := store.getToken(tid); !ok {
			t.Fatal("expected committed token to persist")
		}
		if len(store.audits()) != 1 {
			t.Fatalf("expected 1 committed audit, got %d", len(store.audits()))
		}
	})

	t.Run("rolls back all changes on error", func(t *testing.T) {
		t.Parallel()
		store := newMemStore()
		txMgr := &memTxManager{store: store}
		userRepo := &memUserRepo{store: store}
		tokenRepo := &memRefreshTokenRepo{store: store}
		auditRepo := &memAuditLogRepo{store: store}

		seedUser := &models.User{FullName: "Seed User", Email: "seed@crowdline.et", PasswordHash: "h", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1}
		if err := userRepo.Create(ctx, seedUser); err != nil {
			t.Fatalf("seed user: %v", err)
		}

		boom := errors.New("simulated failure")
		err := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
			if _, err := userRepo.UpdateStatus(txCtx, seedUser.ID, false, true); err != nil {
				return err
			}
			if err := tokenRepo.Create(txCtx, &models.RefreshToken{UserID: seedUser.ID, FamilyID: uuid.New(), TokenHash: "rb-hash", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
				return err
			}
			if err := auditRepo.Create(txCtx, &models.AuditLog{UserID: &seedUser.ID, Action: "SHOULD_ROLLBACK", EntityType: "user"}); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("expected simulated failure error, got %v", err)
		}

		after, ok := store.getUser(seedUser.ID)
		if !ok || !after.IsActive || after.TokenVersion != 1 {
			t.Fatalf("expected seed user restored, got %+v", after)
		}
		if len(store.tokensByUser(seedUser.ID)) != 0 {
			t.Fatal("expected token insert rolled back")
		}
		if len(store.audits()) != 0 {
			t.Fatal("expected audit log rolled back")
		}
	})

	t.Run("recovers lock and rolls back state on panic", func(t *testing.T) {
		t.Parallel()
		store := newMemStore()
		txMgr := &memTxManager{store: store}
		userRepo := &memUserRepo{store: store}

		var panicked any
		func() {
			defer func() {
				panicked = recover()
			}()
			_ = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
				if err := userRepo.Create(txCtx, &models.User{FullName: "Panic User", Email: "panic@crowdline.et", PasswordHash: "h", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1}); err != nil {
					return err
				}
				panic("unexpected panic inside tx")
			})
		}()

		if panicked == nil {
			t.Fatal("expected panic to propagate")
		}
		if _, err := userRepo.GetByEmail(ctx, "panic@crowdline.et"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected panicked tx user to roll back, got err=%v", err)
		}

		// Subsequent transaction must not deadlock on txMu.
		if err := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
			return userRepo.Create(txCtx, &models.User{FullName: "After Panic", Email: "after-panic@crowdline.et", PasswordHash: "h", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1})
		}); err != nil {
			t.Fatalf("subsequent transaction after panic failed: %v", err)
		}
	})

	t.Run("concurrent rollback does not erase another transactions commit", func(t *testing.T) {
		t.Parallel()
		store := newMemStore()
		txMgr := &memTxManager{store: store}
		userRepo := &memUserRepo{store: store}

		const workers = 10
		var wg sync.WaitGroup
		wg.Add(workers * 2)

		for i := 0; i < workers; i++ {
			idx := i
			go func() {
				defer wg.Done()
				_ = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
					return userRepo.Create(txCtx, &models.User{
						FullName:     fmt.Sprintf("Winner %d", idx),
						Email:        fmt.Sprintf("winner-%d@crowdline.et", idx),
						PasswordHash: "h",
						Role:         models.RoleCustomer,
						IsActive:     true,
						TokenVersion: 1,
					})
				})
			}()
			go func() {
				defer wg.Done()
				_ = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
					if err := userRepo.Create(txCtx, &models.User{
						FullName:     fmt.Sprintf("Loser %d", idx),
						Email:        fmt.Sprintf("loser-%d@crowdline.et", idx),
						PasswordHash: "h",
						Role:         models.RoleCustomer,
						IsActive:     true,
						TokenVersion: 1,
					}); err != nil {
						return err
					}
					return errors.New("rollback this tx")
				})
			}()
		}
		wg.Wait()

		users, total, err := userRepo.List(ctx, repositories.UserListFilter{Page: 1, Limit: 100})
		if err != nil {
			t.Fatalf("List failed: %v", err)
		}
		if total != workers || len(users) != workers {
			t.Fatalf("expected all %d committed users preserved and all rollbacks reverted, got total=%d len=%d", workers, total, len(users))
		}
	})

	t.Run("nested WithinTransaction reuses outer transaction without deadlock", func(t *testing.T) {
		t.Parallel()
		store := newMemStore()
		txMgr := &memTxManager{store: store}
		userRepo := &memUserRepo{store: store}

		err := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
			if err := txMgr.WithinTransaction(txCtx, func(innerCtx context.Context) error {
				return userRepo.Create(innerCtx, &models.User{FullName: "Nested", Email: "nested@crowdline.et", PasswordHash: "h", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1})
			}); err != nil {
				return err
			}
			return errors.New("outer fails")
		})
		if err == nil {
			t.Fatal("expected outer error")
		}
		if _, err := userRepo.GetByEmail(ctx, "nested@crowdline.et"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected nested write rolled back with outer tx, got %v", err)
		}
	})
}

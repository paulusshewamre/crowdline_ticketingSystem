package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type stubTxKey struct{}

type stubStore struct {
	txMu    sync.Mutex
	mu      sync.Mutex
	byEmail map[string]models.User
	audits  []models.AuditLog
}

type stubTxState struct {
	mu      sync.Mutex
	byEmail map[string]models.User
	audits  []models.AuditLog
}

func newStubStore() *stubStore {
	return &stubStore{
		byEmail: make(map[string]models.User),
		audits:  make([]models.AuditLog, 0),
	}
}

func (s *stubStore) cloneLocked() (map[string]models.User, []models.AuditLog) {
	users := make(map[string]models.User, len(s.byEmail))
	for k, v := range s.byEmail {
		users[k] = v
	}
	audits := make([]models.AuditLog, len(s.audits))
	copy(audits, s.audits)
	return users, audits
}

type stubTx struct {
	store *stubStore
}

func (tx *stubTx) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	tx.store.txMu.Lock()
	defer tx.store.txMu.Unlock()

	tx.store.mu.Lock()
	usersCopy, auditsCopy := tx.store.cloneLocked()
	tx.store.mu.Unlock()

	txState := &stubTxState{
		byEmail: usersCopy,
		audits:  auditsCopy,
	}
	txCtx := context.WithValue(ctx, stubTxKey{}, txState)

	if err := fn(txCtx); err != nil {
		// Discard uncommitted txState on error; concurrent commits in tx.store remain intact.
		return err
	}

	tx.store.mu.Lock()
	tx.store.byEmail = txState.byEmail
	tx.store.audits = txState.audits
	tx.store.mu.Unlock()
	return nil
}

type stubUsers struct {
	store     *stubStore
	getErr    error
	createErr error
	onCreate  func()
}

func (s *stubUsers) Create(ctx context.Context, u *models.User) error {
	if s.onCreate != nil {
		s.onCreate()
	}
	if s.createErr != nil {
		return s.createErr
	}

	email := strings.ToLower(strings.TrimSpace(u.Email))

	// Check committed store (models DB unique index authority across concurrent connections).
	s.store.mu.Lock()
	_, committedExists := s.store.byEmail[email]
	s.store.mu.Unlock()
	if committedExists {
		return domain.NewError(domain.ErrConflict, "EMAIL_ALREADY_EXISTS", "A user with this email already exists", nil)
	}

	if txState, ok := ctx.Value(stubTxKey{}).(*stubTxState); ok && txState != nil {
		txState.mu.Lock()
		defer txState.mu.Unlock()
		if _, exists := txState.byEmail[email]; exists {
			return domain.NewError(domain.ErrConflict, "EMAIL_ALREADY_EXISTS", "A user with this email already exists", nil)
		}
		if u.ID == uuid.Nil {
			u.ID = uuid.New()
		}
		u.Email = email
		txState.byEmail[email] = *u
		return nil
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	u.Email = email
	s.store.byEmail[email] = *u
	return nil
}

func (s *stubUsers) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	if txState, ok := ctx.Value(stubTxKey{}).(*stubTxState); ok && txState != nil {
		txState.mu.Lock()
		defer txState.mu.Unlock()
		for _, u := range txState.byEmail {
			if u.ID == id {
				cp := u
				return &cp, nil
			}
		}
		return nil, domain.ErrNotFound
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	for _, u := range s.store.byEmail {
		if u.ID == id {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *stubUsers) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return s.GetByID(ctx, id)
}

func (s *stubUsers) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}

	normalized := strings.ToLower(strings.TrimSpace(email))
	if txState, ok := ctx.Value(stubTxKey{}).(*stubTxState); ok && txState != nil {
		txState.mu.Lock()
		defer txState.mu.Unlock()
		u, ok := txState.byEmail[normalized]
		if !ok {
			return nil, domain.ErrNotFound
		}
		cp := u
		return &cp, nil
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	u, ok := s.store.byEmail[normalized]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := u
	return &cp, nil
}

func (s *stubUsers) UpdateProfile(context.Context, uuid.UUID, string, *string) (*models.User, error) {
	return nil, nil
}

func (s *stubUsers) UpdatePasswordAndBumpTokenVersion(context.Context, uuid.UUID, string) (*models.User, error) {
	return nil, nil
}

func (s *stubUsers) UpdateStatus(context.Context, uuid.UUID, bool, bool) (*models.User, error) {
	return nil, nil
}

func (s *stubUsers) List(context.Context, repositories.UserListFilter) ([]models.User, int64, error) {
	return nil, 0, nil
}

type stubAudits struct {
	store *stubStore
	err   error
}

func (a *stubAudits) Create(ctx context.Context, entry *models.AuditLog) error {
	if a.err != nil {
		return a.err
	}
	if txState, ok := ctx.Value(stubTxKey{}).(*stubTxState); ok && txState != nil {
		txState.mu.Lock()
		defer txState.mu.Unlock()
		txState.audits = append(txState.audits, *entry)
		return nil
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	a.store.audits = append(a.store.audits, *entry)
	return nil
}

func TestSeedAdminIdempotentAndRoleSafe(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store := newStubStore()
	tx := &stubTx{store: store}
	users := &stubUsers{store: store}
	audits := &stubAudits{store: store}
	cfg := seedConfig{
		FullName: "CROWDLINE Admin",
		Email:    "admin@crowdline.et",
		Password: "SuperSecretAdminPassword123!",
	}

	// First run creates active ADMIN with bcrypt cost 12 and logs ADMIN_SEEDED
	admin, created, err := seedAdmin(ctx, tx, users, audits, cfg)
	if err != nil {
		t.Fatalf("first seedAdmin failed: %v", err)
	}
	if !created || admin.Role != models.RoleAdmin || !admin.IsActive || admin.TokenVersion != 1 {
		t.Fatalf("unexpected seeded admin: created=%v user=%+v", created, admin)
	}
	cost, err := bcrypt.Cost([]byte(admin.PasswordHash))
	if err != nil || cost != utils.DefaultBcryptCost {
		t.Fatalf("expected bcrypt cost %d, got cost=%d err=%v", utils.DefaultBcryptCost, cost, err)
	}
	if !utils.VerifyPassword(cfg.Password, admin.PasswordHash) {
		t.Fatal("stored admin password hash does not match configured password")
	}
	if len(store.audits) != 1 || store.audits[0].Action != "ADMIN_SEEDED" {
		t.Fatalf("expected 1 ADMIN_SEEDED audit entry, got %+v", store.audits)
	}
	var auditDetails map[string]string
	if err := json.Unmarshal(store.audits[0].Details, &auditDetails); err != nil || auditDetails["email"] != "admin@crowdline.et" {
		t.Fatalf("unexpected audit details: %s err=%v", store.audits[0].Details, err)
	}

	// Second run is a clean idempotent no-op
	again, createdAgain, err := seedAdmin(ctx, tx, users, audits, cfg)
	if err != nil {
		t.Fatalf("second seedAdmin failed: %v", err)
	}
	if createdAgain || again.ID != admin.ID {
		t.Fatalf("expected idempotent no-op on second run, got created=%v id=%s", createdAgain, again.ID)
	}
	if len(store.audits) != 1 {
		t.Fatalf("expected no duplicate audit log on idempotent skip, got %d", len(store.audits))
	}

	// Existing CUSTOMER or ORGANIZER must never be escalated to ADMIN
	for _, nonAdmin := range []models.User{
		{ID: uuid.New(), Email: "customer@crowdline.et", Role: models.RoleCustomer, IsActive: true},
		{ID: uuid.New(), Email: "organizer@crowdline.et", Role: models.RoleOrganizer, IsActive: true},
	} {
		store.byEmail[nonAdmin.Email] = nonAdmin
		_, _, err = seedAdmin(ctx, tx, users, audits, seedConfig{
			FullName: "Escalation Attempt",
			Email:    nonAdmin.Email,
			Password: "SuperSecretAdminPassword123!",
		})
		if err == nil || !strings.Contains(err.Error(), "refusing to escalate role") {
			t.Fatalf("expected role-escalation error for %s, got %v", nonAdmin.Role, err)
		}
		if store.byEmail[nonAdmin.Email].Role != nonAdmin.Role {
			t.Fatalf("existing %s role must remain unchanged", nonAdmin.Role)
		}
	}

	// Existing inactive ADMIN must fail clearly without modifying status or writing audit
	store.byEmail["inactive-admin@crowdline.et"] = models.User{
		ID:       uuid.New(),
		Email:    "inactive-admin@crowdline.et",
		Role:     models.RoleAdmin,
		IsActive: false,
	}
	_, _, err = seedAdmin(ctx, tx, users, audits, seedConfig{
		FullName: "Inactive Admin",
		Email:    "inactive-admin@crowdline.et",
		Password: "SuperSecretAdminPassword123!",
	})
	if err == nil || !strings.Contains(err.Error(), "deactivated") {
		t.Fatalf("expected deactivated admin error, got %v", err)
	}
	if store.byEmail["inactive-admin@crowdline.et"].IsActive {
		t.Fatal("deactivated admin must not be silently reactivated")
	}
}

func TestSeedAdminConcurrencyAndRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("rolls back created admin when audit logging fails", func(t *testing.T) {
		t.Parallel()
		store := newStubStore()
		tx := &stubTx{store: store}
		users := &stubUsers{store: store}
		audits := &stubAudits{store: store, err: errors.New("audit insert failed")}

		_, _, err := seedAdmin(ctx, tx, users, audits, seedConfig{
			FullName: "Rollback Admin",
			Email:    "rollback-admin@crowdline.et",
			Password: "SuperSecretAdminPassword123!",
		})
		if err == nil {
			t.Fatal("expected error when audit logging fails")
		}
		if _, exists := store.byEmail["rollback-admin@crowdline.et"]; exists {
			t.Fatal("expected user creation rolled back when audit logging fails")
		}
		if len(store.audits) != 0 {
			t.Fatalf("expected zero audit logs after rollback, got %d", len(store.audits))
		}
	})

	t.Run("handles concurrent active ADMIN creation via DB unique conflict cleanly", func(t *testing.T) {
		t.Parallel()
		store := newStubStore()
		tx := &stubTx{store: store}
		audits := &stubAudits{store: store}
		winnerID := uuid.New()

		var injectOnce sync.Once
		users := &stubUsers{
			store: store,
			onCreate: func() {
				// Simulate another seed-admin instance committing right after GetByEmail returned ErrNotFound.
				injectOnce.Do(func() {
					store.mu.Lock()
					store.byEmail["race-admin@crowdline.et"] = models.User{
						ID:           winnerID,
						FullName:     "Concurrent Winner",
						Email:        "race-admin@crowdline.et",
						PasswordHash: "winner-hash",
						Role:         models.RoleAdmin,
						IsActive:     true,
						TokenVersion: 1,
					}
					store.mu.Unlock()
				})
			},
		}

		existing, created, err := seedAdmin(ctx, tx, users, audits, seedConfig{
			FullName: "Concurrent Loser",
			Email:    "race-admin@crowdline.et",
			Password: "SuperSecretAdminPassword123!",
		})
		if err != nil {
			t.Fatalf("expected graceful concurrent active ADMIN recovery, got %v", err)
		}
		if created || existing.ID != winnerID {
			t.Fatalf("expected created=false and winnerID=%s, got created=%v id=%s", winnerID, created, existing.ID)
		}
		if len(store.audits) != 0 {
			t.Fatalf("concurrent conflict loser must not emit duplicate audit log, got %d", len(store.audits))
		}
	})

	t.Run("rejects concurrent unique conflict when winner is non-ADMIN or inactive ADMIN", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name   string
			winner models.User
			want   string
		}{
			{
				name: "concurrent CUSTOMER",
				winner: models.User{
					ID:       uuid.New(),
					Email:    "race-nonadmin@crowdline.et",
					Role:     models.RoleCustomer,
					IsActive: true,
				},
				want: "refusing to escalate role",
			},
			{
				name: "concurrent inactive ADMIN",
				winner: models.User{
					ID:       uuid.New(),
					Email:    "race-inactive@crowdline.et",
					Role:     models.RoleAdmin,
					IsActive: false,
				},
				want: "deactivated",
			},
		}

		for _, tc := range cases {
			c := tc
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				store := newStubStore()
				tx := &stubTx{store: store}
				audits := &stubAudits{store: store}

				var once sync.Once
				users := &stubUsers{
					store: store,
					onCreate: func() {
						once.Do(func() {
							store.mu.Lock()
							store.byEmail[c.winner.Email] = c.winner
							store.mu.Unlock()
						})
					},
				}

				_, _, err := seedAdmin(ctx, tx, users, audits, seedConfig{
					FullName: "Seed Attempt",
					Email:    c.winner.Email,
					Password: "SuperSecretAdminPassword123!",
				})
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("expected error containing %q, got %v", c.want, err)
				}
			})
		}
	})

	t.Run("parallel seedAdmin goroutines yield exactly one creator", func(t *testing.T) {
		t.Parallel()
		store := newStubStore()
		tx := &stubTx{store: store}
		users := &stubUsers{store: store}
		audits := &stubAudits{store: store}
		cfg := seedConfig{
			FullName: "Parallel Admin",
			Email:    "parallel-admin@crowdline.et",
			Password: "SuperSecretAdminPassword123!",
		}

		const workers = 4
		start := make(chan struct{})
		type res struct {
			created bool
			err     error
		}
		results := make(chan res, workers)
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				<-start
				_, created, err := seedAdmin(ctx, tx, users, audits, cfg)
				results <- res{created: created, err: err}
			}()
		}
		close(start)
		wg.Wait()
		close(results)

		createdCount := 0
		for r := range results {
			if r.err != nil {
				t.Fatalf("unexpected concurrent seedAdmin error: %v", r.err)
			}
			if r.created {
				createdCount++
			}
		}
		if createdCount != 1 {
			t.Fatalf("expected exactly 1 creator across %d concurrent callers, got %d", workers, createdCount)
		}
		if len(store.audits) != 1 {
			t.Fatalf("expected exactly 1 ADMIN_SEEDED audit entry, got %d", len(store.audits))
		}
	})

	t.Run("propagates unexpected repository errors", func(t *testing.T) {
		t.Parallel()
		store := newStubStore()
		tx := &stubTx{store: store}
		audits := &stubAudits{store: store}

		dbErr := errors.New("connection reset by peer")
		usersGetFail := &stubUsers{store: store, getErr: dbErr}
		if _, _, err := seedAdmin(ctx, tx, usersGetFail, audits, seedConfig{
			FullName: "Admin",
			Email:    "err@crowdline.et",
			Password: "SuperSecretAdminPassword123!",
		}); !errors.Is(err, dbErr) {
			t.Fatalf("expected GetByEmail error propagated, got %v", err)
		}

		usersCreateFail := &stubUsers{store: store, createErr: dbErr}
		if _, _, err := seedAdmin(ctx, tx, usersCreateFail, audits, seedConfig{
			FullName: "Admin",
			Email:    "err@crowdline.et",
			Password: "SuperSecretAdminPassword123!",
		}); !errors.Is(err, dbErr) {
			t.Fatalf("expected Create error propagated, got %v", err)
		}
	})
}

func TestLoadSeedConfigValidation(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://crowdline_app:pass@localhost:5432/crowdline_dev?sslmode=disable")
	t.Setenv("SEED_ADMIN_EMAIL", "admin@crowdline.et")
	t.Setenv("SEED_ADMIN_PASSWORD", "StrongAdminPassword123!")
	t.Setenv("SEED_ADMIN_FULL_NAME", "")

	cfg, err := loadSeedConfig()
	if err != nil {
		t.Fatalf("expected valid default config, got %v", err)
	}
	if cfg.FullName != "Crowdline System Admin" {
		t.Fatalf("expected default full name, got %q", cfg.FullName)
	}

	invalidCases := []struct {
		name string
		env  map[string]string
	}{
		{name: "missing DATABASE_URL", env: map[string]string{"DATABASE_URL": "   "}},
		{name: "missing email", env: map[string]string{"SEED_ADMIN_EMAIL": ""}},
		{name: "invalid email", env: map[string]string{"SEED_ADMIN_EMAIL": "not-an-email"}},
		{name: "short full name", env: map[string]string{"SEED_ADMIN_FULL_NAME": "A"}},
		{name: "empty password", env: map[string]string{"SEED_ADMIN_PASSWORD": ""}},
		{name: "short password (7 bytes)", env: map[string]string{"SEED_ADMIN_PASSWORD": "1234567"}},
		{name: "over-max password (73 bytes)", env: map[string]string{"SEED_ADMIN_PASSWORD": strings.Repeat("a", 73)}},
		{name: "over-max UTF-8 password (75 bytes)", env: map[string]string{"SEED_ADMIN_PASSWORD": strings.Repeat("ሀ", 25)}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://crowdline_app:pass@localhost:5432/crowdline_dev?sslmode=disable")
			t.Setenv("SEED_ADMIN_EMAIL", "admin@crowdline.et")
			t.Setenv("SEED_ADMIN_PASSWORD", "StrongAdminPassword123!")
			t.Setenv("SEED_ADMIN_FULL_NAME", "CROWDLINE Admin")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if _, err := loadSeedConfig(); err == nil {
				t.Fatalf("expected loadSeedConfig to reject %s", tc.name)
			}
		})
	}
}

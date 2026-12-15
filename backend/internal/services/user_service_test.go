package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type userTestHarness struct {
	store     *memStore
	userRepo  *memUserRepo
	tokenRepo *memRefreshTokenRepo
	service   *UserService

	clockMu sync.Mutex
	now     time.Time
}

func newUserTestHarness(t *testing.T) *userTestHarness {
	t.Helper()

	store := newMemStore()
	userRepo := &memUserRepo{store: store}
	tokenRepo := &memRefreshTokenRepo{store: store}
	svc, err := NewUserService(
		&memTxManager{store: store},
		userRepo,
		tokenRepo,
		&memAuditLogRepo{store: store},
	)
	if err != nil {
		t.Fatalf("NewUserService: %v", err)
	}

	h := &userTestHarness{
		store:     store,
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		service:   svc,
		now:       time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC),
	}
	clock := func() time.Time {
		h.clockMu.Lock()
		defer h.clockMu.Unlock()
		return h.now
	}
	store.setNow(clock)
	svc.now = clock
	return h
}

func (h *userTestHarness) advance(d time.Duration) {
	h.clockMu.Lock()
	h.now = h.now.Add(d)
	h.clockMu.Unlock()
}

func (h *userTestHarness) currentTime() time.Time {
	h.clockMu.Lock()
	defer h.clockMu.Unlock()
	return h.now
}

func TestNewUserServiceValidation(t *testing.T) {
	t.Parallel()

	store := newMemStore()
	tx := &memTxManager{store: store}
	ur := &memUserRepo{store: store}
	tr := &memRefreshTokenRepo{store: store}
	ar := &memAuditLogRepo{store: store}

	cases := []struct {
		name string
		tx   repositories.TransactionManager
		ur   repositories.UserRepository
		tr   repositories.RefreshTokenRepository
		ar   repositories.AuditLogRepository
	}{
		{name: "nil txManager", ur: ur, tr: tr, ar: ar},
		{name: "nil userRepo", tx: tx, tr: tr, ar: ar},
		{name: "nil tokenRepo", tx: tx, ur: ur, ar: ar},
		{name: "nil auditRepo", tx: tx, ur: ur, tr: tr},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := NewUserService(tc.tx, tc.ur, tc.tr, tc.ar); err == nil {
				t.Fatalf("expected NewUserService to fail for %s", tc.name)
			}
		})
	}
}

func TestUserServiceListUsers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newUserTestHarness(t)

	seed := []models.User{
		{FullName: "Admin One", Email: "admin@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleAdmin, IsActive: true, TokenVersion: 1},
		{FullName: "Organizer Active", Email: "org1@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleOrganizer, IsActive: true, TokenVersion: 1},
		{FullName: "Organizer Suspended", Email: "org2@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleOrganizer, IsActive: false, TokenVersion: 2},
		{FullName: "Customer Alpha", Email: "alpha@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1},
		{FullName: "Customer Beta", Email: "beta@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1},
		{FullName: "Customer Gamma", Email: "gamma@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1},
		{FullName: "Customer Delta", Email: "delta@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1},
		{FullName: "Customer Epsilon", Email: "epsilon@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleCustomer, IsActive: true, TokenVersion: 1},
		{FullName: "Customer Inactive", Email: "inactive-cust@crowdline.et", PasswordHash: "$2a$12$secret", Role: models.RoleCustomer, IsActive: false, TokenVersion: 1},
	}
	for i := range seed {
		h.advance(time.Second)
		if err := h.userRepo.Create(ctx, &seed[i]); err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
	}

	t.Run("role, active status, search, and combined filters", func(t *testing.T) {
		t.Parallel()

		// Role filter (case-insensitive & trimmed)
		admins, page, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{Role: " admin "})
		if err != nil {
			t.Fatalf("ListUsers role=admin: %v", err)
		}
		if len(admins) != 1 || page.Total != 1 || admins[0].Email != "admin@crowdline.et" {
			t.Fatalf("unexpected admin filter result: items=%+v page=%+v", admins, page)
		}

		// Active-status filter (case-insensitive & trimmed)
		inactive, page, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{IsActive: " FALSE "})
		if err != nil {
			t.Fatalf("ListUsers is_active=false: %v", err)
		}
		if len(inactive) != 2 || page.Total != 2 || page.TotalPages != 1 {
			t.Fatalf("unexpected inactive filter result: len=%d page=%+v", len(inactive), page)
		}

		// Search filter matching FullName or Email
		byName, page, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{Query: "Gamma"})
		if err != nil {
			t.Fatalf("ListUsers query=Gamma: %v", err)
		}
		if len(byName) != 1 || page.Total != 1 || byName[0].Email != "gamma@crowdline.et" {
			t.Fatalf("unexpected name search result: items=%+v page=%+v", byName, page)
		}

		// Combined role + is_active + query filter
		combined, page, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{
			Role:     "organizer",
			IsActive: "false",
			Query:    "org2",
			Page:     1,
			Limit:    10,
		})
		if err != nil {
			t.Fatalf("ListUsers combined: %v", err)
		}
		if len(combined) != 1 || combined[0].Email != "org2@crowdline.et" || page.Total != 1 || page.TotalPages != 1 {
			t.Fatalf("unexpected combined filter result: items=%+v page=%+v", combined, page)
		}

		// DTO JSON must never expose password_hash
		raw, err := json.Marshal(combined)
		if err != nil {
			t.Fatalf("marshal list response: %v", err)
		}
		if strings.Contains(string(raw), "password") || strings.Contains(string(raw), "$2a$") {
			t.Fatalf("ListUsers leaked password hash: %s", raw)
		}
	})

	t.Run("multi-page pagination, boundaries, and empty pages", func(t *testing.T) {
		t.Parallel()

		// 5 active customers (Alpha..Epsilon) -> Limit 2 yields 3 pages (2, 2, 1)
		seen := make(map[string]bool)
		expectedCounts := []int{2, 2, 1}
		for p, wantCount := range expectedCounts {
			pageNum := p + 1
			items, meta, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{
				Role:     "CUSTOMER",
				IsActive: "true",
				Page:     pageNum,
				Limit:    2,
			})
			if err != nil {
				t.Fatalf("ListUsers page %d: %v", pageNum, err)
			}
			if len(items) != wantCount {
				t.Fatalf("page %d: expected %d items, got %d", pageNum, wantCount, len(items))
			}
			if meta.Page != pageNum || meta.Limit != 2 || meta.Total != 5 || meta.TotalPages != 3 {
				t.Fatalf("page %d: unexpected metadata %+v", pageNum, meta)
			}
			for _, it := range items {
				if seen[it.Email] {
					t.Fatalf("duplicate user %s across pages", it.Email)
				}
				seen[it.Email] = true
			}
		}
		if len(seen) != 5 {
			t.Fatalf("expected 5 unique users across pages, got %d", len(seen))
		}

		// Page beyond available results -> empty slice with preserved Total & TotalPages
		beyond, meta, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{
			Role:     "CUSTOMER",
			IsActive: "true",
			Page:     4,
			Limit:    2,
		})
		if err != nil {
			t.Fatalf("ListUsers beyond end: %v", err)
		}
		if len(beyond) != 0 || meta.Total != 5 || meta.TotalPages != 3 {
			t.Fatalf("expected empty beyond-end page with Total=5 TotalPages=3, got len=%d meta=%+v", len(beyond), meta)
		}

		// Zero matching records -> empty slice, Total=0, TotalPages=0
		zeroItems, zeroMeta, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{Query: "no-such-user"})
		if err != nil {
			t.Fatalf("ListUsers zero match: %v", err)
		}
		if len(zeroItems) != 0 || zeroMeta.Total != 0 || zeroMeta.TotalPages != 0 {
			t.Fatalf("expected zero-match empty page, got len=%d meta=%+v", len(zeroItems), zeroMeta)
		}

		// Default pagination (Page=0, Limit=0 -> Page=1, Limit=20) and boundary limits 1 & 100
		allItems, defaultMeta, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{})
		if err != nil {
			t.Fatalf("ListUsers defaults: %v", err)
		}
		if len(allItems) != len(seed) || defaultMeta.Page != 1 || defaultMeta.Limit != 20 || defaultMeta.Total != int64(len(seed)) || defaultMeta.TotalPages != 1 {
			t.Fatalf("unexpected default pagination: len=%d meta=%+v", len(allItems), defaultMeta)
		}

		oneItem, minMeta, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{Page: 1, Limit: 1})
		if err != nil || len(oneItem) != 1 || minMeta.Limit != 1 || minMeta.TotalPages != int64(len(seed)) {
			t.Fatalf("unexpected Limit=1 result: len=%d meta=%+v err=%v", len(oneItem), minMeta, err)
		}

		maxItems, maxMeta, err := h.service.ListUsers(ctx, dto.AdminUsersQuery{Page: 1, Limit: 100})
		if err != nil || len(maxItems) != len(seed) || maxMeta.Limit != 100 || maxMeta.TotalPages != 1 {
			t.Fatalf("unexpected Limit=100 result: len=%d meta=%+v err=%v", len(maxItems), maxMeta, err)
		}
	})

	t.Run("rejects invalid filter and pagination values", func(t *testing.T) {
		t.Parallel()

		invalidCases := []struct {
			name  string
			query dto.AdminUsersQuery
			code  string
		}{
			{name: "negative page", query: dto.AdminUsersQuery{Page: -1}, code: "INVALID_PAGE"},
			{name: "negative limit", query: dto.AdminUsersQuery{Limit: -1}, code: "INVALID_LIMIT"},
			{name: "limit exceeds max 100", query: dto.AdminUsersQuery{Limit: 101}, code: "INVALID_LIMIT"},
			{name: "invalid role", query: dto.AdminUsersQuery{Role: "SUPERUSER"}, code: "INVALID_ROLE_FILTER"},
			{name: "invalid is_active word", query: dto.AdminUsersQuery{IsActive: "maybe"}, code: "INVALID_ACTIVE_FILTER"},
			{name: "invalid is_active numeric", query: dto.AdminUsersQuery{IsActive: "1"}, code: "INVALID_ACTIVE_FILTER"},
		}

		for _, tc := range invalidCases {
			_, _, err := h.service.ListUsers(ctx, tc.query)
			assertDomainErrorCode(t, err, domain.ErrValidation, tc.code)
		}
	})
}

func TestUserServiceUpdateUserStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newUserTestHarness(t)

	admin := &models.User{
		FullName:     "System Admin",
		Email:        "admin@crowdline.et",
		PasswordHash: "hash",
		Role:         models.RoleAdmin,
		IsActive:     true,
		TokenVersion: 1,
	}
	target := &models.User{
		FullName:     "Target Customer",
		Email:        "customer@crowdline.et",
		PasswordHash: "hash",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	unrelated := &models.User{
		FullName:     "Unrelated Customer",
		Email:        "unrelated@crowdline.et",
		PasswordHash: "hash",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	for _, u := range []*models.User{admin, target, unrelated} {
		if err := h.userRepo.Create(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.Email, err)
		}
	}

	targetToken1 := &models.RefreshToken{
		UserID:    target.ID,
		FamilyID:  uuid.New(),
		TokenHash: "target-session-1",
		ExpiresAt: h.currentTime().Add(7 * 24 * time.Hour),
	}
	targetToken2 := &models.RefreshToken{
		UserID:    target.ID,
		FamilyID:  uuid.New(),
		TokenHash: "target-session-2",
		ExpiresAt: h.currentTime().Add(7 * 24 * time.Hour),
	}
	unrelatedToken := &models.RefreshToken{
		UserID:    unrelated.ID,
		FamilyID:  uuid.New(),
		TokenHash: "unrelated-session",
		ExpiresAt: h.currentTime().Add(7 * 24 * time.Hour),
	}
	for _, tok := range []*models.RefreshToken{targetToken1, targetToken2, unrelatedToken} {
		if err := h.tokenRepo.Create(ctx, tok); err != nil {
			t.Fatalf("create token %s: %v", tok.TokenHash, err)
		}
	}

	// Validation & authorization checks
	if _, err := h.service.UpdateUserStatus(ctx, uuid.Nil, target.ID, false, "127.0.0.1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for nil actorAdminID, got %v", err)
	}
	_, invalidTargetErr := h.service.UpdateUserStatus(ctx, admin.ID, uuid.Nil, false, "127.0.0.1")
	assertDomainErrorCode(t, invalidTargetErr, domain.ErrValidation, "INVALID_USER_ID")

	// Admin cannot deactivate themselves; state remains unchanged
	_, selfErr := h.service.UpdateUserStatus(ctx, admin.ID, admin.ID, false, "127.0.0.1")
	assertDomainErrorCode(t, selfErr, domain.ErrForbidden, "SELF_DEACTIVATION_FORBIDDEN")
	storedAdmin, _ := h.store.getUser(admin.ID)
	if !storedAdmin.IsActive || storedAdmin.TokenVersion != 1 || len(h.store.audits()) != 0 {
		t.Fatalf("self-deactivation rejection must not mutate state: %+v", storedAdmin)
	}

	// Non-existent target returns ErrNotFound
	_, notFoundErr := h.service.UpdateUserStatus(ctx, admin.ID, uuid.New(), false, "127.0.0.1")
	assertDomainErrorCode(t, notFoundErr, domain.ErrNotFound, "USER_NOT_FOUND")

	// Deactivating target increments token_version, revokes all active refresh tokens, leaves unrelated user intact, and writes audit log
	deactivated, err := h.service.UpdateUserStatus(ctx, admin.ID, target.ID, false, "198.51.100.20")
	if err != nil {
		t.Fatalf("deactivate user failed: %v", err)
	}
	if deactivated.IsActive {
		t.Fatal("expected IsActive=false after deactivation")
	}

	storedTarget, ok := h.store.getUser(target.ID)
	if !ok || storedTarget.TokenVersion != 2 || storedTarget.IsActive {
		t.Fatalf("expected TokenVersion=2 and IsActive=false, got %+v", storedTarget)
	}
	for _, tok := range h.store.tokensByUser(target.ID) {
		if tok.RevokedAt == nil || tok.RevokeReason == nil || *tok.RevokeReason != models.RevokeReasonUserDeactivated {
			t.Fatalf("expected target refresh token revoked with USER_DEACTIVATED, got %+v", tok)
		}
	}
	storedUnrelatedTok, _ := h.store.getToken(unrelatedToken.ID)
	if storedUnrelatedTok.RevokedAt != nil {
		t.Fatalf("unrelated user's refresh token must remain active, got %+v", storedUnrelatedTok)
	}

	audits := h.store.audits()
	if len(audits) != 1 || audits[0].Action != "USER_DEACTIVATED" {
		t.Fatalf("expected USER_DEACTIVATED audit log, got %+v", audits)
	}
	if audits[0].UserID == nil || *audits[0].UserID != admin.ID ||
		audits[0].EntityID == nil || *audits[0].EntityID != target.ID ||
		audits[0].IPAddress == nil || *audits[0].IPAddress != "198.51.100.20" {
		t.Fatalf("unexpected deactivation audit metadata: %+v", audits[0])
	}
	var deactDetails map[string]any
	if err := json.Unmarshal(audits[0].Details, &deactDetails); err != nil {
		t.Fatalf("unmarshal deactivation details: %v", err)
	}
	if deactDetails["target_user_id"] != target.ID.String() ||
		deactDetails["previous_is_active"] != true ||
		deactDetails["is_active"] != false ||
		fmt.Sprint(deactDetails["token_version"]) != "2" {
		t.Fatalf("unexpected deactivation audit details: %+v", deactDetails)
	}

	// Reactivating restores IsActive=true without resetting token_version or restoring previously revoked refresh tokens
	reactivated, err := h.service.UpdateUserStatus(ctx, admin.ID, target.ID, true, "198.51.100.21")
	if err != nil {
		t.Fatalf("reactivate user failed: %v", err)
	}
	if !reactivated.IsActive {
		t.Fatal("expected IsActive=true after reactivation")
	}
	afterReactivate, _ := h.store.getUser(target.ID)
	if afterReactivate.TokenVersion != 2 {
		t.Fatalf("expected TokenVersion=2 preserved on reactivation, got %d", afterReactivate.TokenVersion)
	}
	for _, tok := range h.store.tokensByUser(target.ID) {
		if tok.RevokedAt == nil || tok.RevokeReason == nil || *tok.RevokeReason != models.RevokeReasonUserDeactivated {
			t.Fatalf("reactivation must NOT restore previously revoked tokens, got %+v", tok)
		}
	}

	audits = h.store.audits()
	if len(audits) != 2 || audits[1].Action != "USER_REACTIVATED" {
		t.Fatalf("expected USER_REACTIVATED audit log, got %+v", audits)
	}
}

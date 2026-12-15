package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type authTestHarness struct {
	store   *memStore
	jwtMgr  *utils.JWTManager
	service *AuthService

	clockMu sync.Mutex
	now     time.Time
}

func newAuthTestHarness(t *testing.T) *authTestHarness {
	t.Helper()

	store := newMemStore()
	jwtMgr, err := utils.NewJWTManager("0123456789abcdef0123456789abcdef", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}

	svc, err := NewAuthService(
		&memTxManager{store: store},
		&memUserRepo{store: store},
		&memRefreshTokenRepo{store: store},
		&memAuditLogRepo{store: store},
		jwtMgr,
		7*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}

	h := &authTestHarness{
		store:   store,
		jwtMgr:  jwtMgr,
		service: svc,
		now:     time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC),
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

func (h *authTestHarness) advance(d time.Duration) {
	h.clockMu.Lock()
	h.now = h.now.Add(d)
	h.clockMu.Unlock()
}

func (h *authTestHarness) currentTime() time.Time {
	h.clockMu.Lock()
	defer h.clockMu.Unlock()
	return h.now
}

type failingAuditRepo struct {
	err error
}

func (f *failingAuditRepo) Create(_ context.Context, _ *models.AuditLog) error {
	return f.err
}

type failingCreateTokenRepo struct {
	repositories.RefreshTokenRepository
	failAfter int
	calls     int
	err       error
}

func (f *failingCreateTokenRepo) Create(ctx context.Context, token *models.RefreshToken) error {
	f.calls++
	if f.calls > f.failAfter {
		return f.err
	}
	return f.RefreshTokenRepository.Create(ctx, token)
}

func assertDomainErrorCode(t *testing.T, err error, sentinel error, wantCode string) {
	t.Helper()

	if !errors.Is(err, sentinel) {
		t.Fatalf("expected error %v, got %v", sentinel, err)
	}
	var domErr *domain.Error
	if !errors.As(err, &domErr) {
		t.Fatalf("expected *domain.Error with code %q, got %T (%v)", wantCode, err, err)
	}
	if domErr.Code != wantCode {
		t.Fatalf("expected error code %q, got %q (msg=%q)", wantCode, domErr.Code, domErr.Message)
	}
}

func TestNewAuthServiceValidation(t *testing.T) {
	t.Parallel()

	store := newMemStore()
	tx := &memTxManager{store: store}
	ur := &memUserRepo{store: store}
	tr := &memRefreshTokenRepo{store: store}
	ar := &memAuditLogRepo{store: store}
	jwtMgr, err := utils.NewJWTManager("0123456789abcdef0123456789abcdef", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}

	cases := []struct {
		name  string
		tx    repositories.TransactionManager
		ur    repositories.UserRepository
		tr    repositories.RefreshTokenRepository
		ar    repositories.AuditLogRepository
		jwt   *utils.JWTManager
		ttl   time.Duration
		valid bool
	}{
		{name: "nil txManager", ur: ur, tr: tr, ar: ar, jwt: jwtMgr, ttl: time.Hour},
		{name: "nil userRepo", tx: tx, tr: tr, ar: ar, jwt: jwtMgr, ttl: time.Hour},
		{name: "nil tokenRepo", tx: tx, ur: ur, ar: ar, jwt: jwtMgr, ttl: time.Hour},
		{name: "nil auditRepo", tx: tx, ur: ur, tr: tr, jwt: jwtMgr, ttl: time.Hour},
		{name: "nil jwtManager", tx: tx, ur: ur, tr: tr, ar: ar, ttl: time.Hour},
		{name: "non-positive ttl falls back to default", tx: tx, ur: ur, tr: tr, ar: ar, jwt: jwtMgr, ttl: 0, valid: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, err := NewAuthService(tc.tx, tc.ur, tc.tr, tc.ar, tc.jwt, tc.ttl)
			if tc.valid {
				if err != nil || svc == nil {
					t.Fatalf("expected valid service, got svc=%v err=%v", svc, err)
				}
				if svc.refreshTokenTTL != DefaultRefreshTokenTTL {
					t.Fatalf("expected DefaultRefreshTokenTTL (%v), got %v", DefaultRefreshTokenTTL, svc.refreshTokenTTL)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected NewAuthService to fail for %s", tc.name)
			}
		})
	}
}

func TestAuthServiceRegister(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("registers CUSTOMER and ORGANIZER with normalized email and audit log", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		phone := "+251911000001"
		cust, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "  Dawit Mekonnen  ",
			Email:    "  Dawit.M@Example.COM ",
			Password: "StrongPassword123!",
			Phone:    &phone,
			Role:     models.RoleCustomer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Register CUSTOMER failed: %v", err)
		}
		if cust.Email != "dawit.m@example.com" || cust.FullName != "Dawit Mekonnen" || !cust.IsActive {
			t.Fatalf("unexpected registered customer DTO: %+v", cust)
		}

		// DTO JSON must never expose password_hash.
		rawJSON, err := json.Marshal(cust)
		if err != nil {
			t.Fatalf("marshal UserResponse: %v", err)
		}
		if strings.Contains(string(rawJSON), "password") || strings.Contains(string(rawJSON), "$2a$") {
			t.Fatalf("UserResponse JSON leaked sensitive password fields: %s", rawJSON)
		}

		org, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Addis Live Events",
			Email:    "org@example.com",
			Password: "StrongPassword123!",
			Role:     models.RoleOrganizer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Register ORGANIZER failed: %v", err)
		}
		if org.Role != models.RoleOrganizer {
			t.Fatalf("expected role ORGANIZER, got %s", org.Role)
		}
		if len(h.store.audits()) != 2 {
			t.Fatalf("expected 2 USER_REGISTERED audit records, got %d", len(h.store.audits()))
		}
	})

	t.Run("rejects ADMIN and invalid roles", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		_, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Rogue Admin",
			Email:    "admin@example.com",
			Password: "StrongPassword123!",
			Role:     models.RoleAdmin,
		}, "127.0.0.1")
		assertDomainErrorCode(t, err, domain.ErrForbidden, "SELF_REGISTRATION_FORBIDDEN")

		_, err = h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Bad Role",
			Email:    "badrole@example.com",
			Password: "StrongPassword123!",
			Role:     models.UserRole("SUPERUSER"),
		}, "127.0.0.1")
		assertDomainErrorCode(t, err, domain.ErrValidation, "INVALID_ROLE")

		if len(h.store.audits()) != 0 {
			t.Fatalf("expected zero audits on rejected registrations, got %d", len(h.store.audits()))
		}
	})

	t.Run("rejects malformed email consistently with DTO validation", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		badEmails := []string{
			"",
			"   ",
			"not-an-email",
			"a@localhost",
			"Alice <alice@example.com>",
			"alice bob@example.com",
			"alice@.example.com",
			"alice@example..com",
			strings.Repeat("a", 250) + "@b.com",
		}

		for _, email := range badEmails {
			_, err := h.service.Register(ctx, dto.RegisterRequest{
				FullName: "Test User",
				Email:    email,
				Password: "StrongPassword123!",
				Role:     models.RoleCustomer,
			}, "127.0.0.1")
			assertDomainErrorCode(t, err, domain.ErrValidation, "INVALID_EMAIL")
		}
	})

	t.Run("rejects duplicate email case-insensitively with 409 Conflict", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		_, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "First User",
			Email:    "user@example.com",
			Password: "StrongPassword123!",
			Role:     models.RoleCustomer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("initial register failed: %v", err)
		}

		_, err = h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Second User",
			Email:    "USER@EXAMPLE.COM",
			Password: "StrongPassword123!",
			Role:     models.RoleOrganizer,
		}, "127.0.0.1")
		assertDomainErrorCode(t, err, domain.ErrConflict, "EMAIL_ALREADY_EXISTS")
	})
}

func TestAuthServiceRegisterPasswordBoundaries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{name: "empty password (0 bytes)", password: "", wantErr: true},
		{name: "below min (7 ASCII bytes)", password: "1234567", wantErr: true},
		{name: "below min (3 runes / 6 UTF-8 bytes)", password: "ééé", wantErr: true},
		{name: "exact min (8 ASCII bytes)", password: "12345678", wantErr: false},
		{name: "exact min via multi-byte UTF-8 (4 runes / 8 bytes)", password: "éééé", wantErr: false},
		{name: "valid mid-range (16 bytes)", password: "ValidPassword123", wantErr: false},
		{name: "exact max (72 ASCII bytes)", password: strings.Repeat("a", utils.MaxPasswordBytes), wantErr: false},
		{name: "exact max via 3-byte UTF-8 (24 runes / 72 bytes)", password: strings.Repeat("€", 24), wantErr: false},
		{name: "above max (73 ASCII bytes)", password: strings.Repeat("a", utils.MaxPasswordBytes+1), wantErr: true},
		{name: "above max via multi-byte UTF-8 (71 runes / 73 bytes)", password: strings.Repeat("a", 70) + "€", wantErr: true},
	}

	for idx, tc := range cases {
		i := idx
		c := tc
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newAuthTestHarness(t)

			_, err := h.service.Register(ctx, dto.RegisterRequest{
				FullName: "Boundary Tester",
				Email:    "boundary-" + string(rune('a'+i)) + "@example.com",
				Password: c.password,
				Role:     models.RoleCustomer,
			}, "127.0.0.1")

			if c.wantErr {
				assertDomainErrorCode(t, err, domain.ErrValidation, "INVALID_PASSWORD_LENGTH")
				return
			}
			if err != nil {
				t.Fatalf("expected password %q (len=%d bytes) to succeed, got %v", c.name, len(c.password), err)
			}
		})
	}
}

func TestAuthServiceLoginAndAntiEnumeration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	h := newAuthTestHarness(t)
	created, err := h.service.Register(ctx, dto.RegisterRequest{
		FullName: "Hanna Tadesse",
		Email:    "hanna@example.com",
		Password: "ValidPassword123!",
		Role:     models.RoleCustomer,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	session, err := h.service.Login(ctx, dto.LoginRequest{
		Email:    "HANNA@EXAMPLE.COM",
		Password: "ValidPassword123!",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if session.Response.AccessToken == "" || session.RawRefreshToken == "" {
		t.Fatal("expected non-empty access token and refresh token")
	}

	claims, err := h.jwtMgr.ParseAccessToken(session.Response.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if claims.UserID != created.ID || claims.TokenVersion != 1 {
		t.Fatalf("unexpected JWT claims: %+v", claims)
	}

	// Verify raw refresh token never entered DB or audit logs.
	for _, tok := range h.store.tokensByUser(created.ID) {
		if tok.TokenHash == session.RawRefreshToken || strings.Contains(tok.TokenHash, session.RawRefreshToken) {
			t.Fatal("raw refresh token must never be stored in refresh_tokens")
		}
		if tok.TokenHash != utils.HashRefreshToken(session.RawRefreshToken) {
			t.Fatalf("expected stored token hash to match SHA-256 digest")
		}
	}
	for _, a := range h.store.audits() {
		if strings.Contains(string(a.Details), session.RawRefreshToken) {
			t.Fatal("raw refresh token must never appear in audit logs")
		}
	}

	// Verify LoginResponse JSON never leaks password hash.
	loginJSON, err := json.Marshal(session.Response)
	if err != nil {
		t.Fatalf("marshal LoginResponse: %v", err)
	}
	if strings.Contains(string(loginJSON), "password_hash") || strings.Contains(string(loginJSON), "$2a$") {
		t.Fatalf("LoginResponse JSON leaked password hash: %s", loginJSON)
	}

	// Verify dummy bcrypt comparison executes on unknown-email path and returns identical error.
	cost, costErr := bcrypt.Cost([]byte(dummyPasswordHash))
	if costErr != nil || cost < utils.MinBcryptCost {
		t.Fatalf("dummyPasswordHash invalid or below cost %d: cost=%d err=%v", utils.MinBcryptCost, cost, costErr)
	}

	type verifyCall struct {
		password string
		hash     string
	}
	var calls []verifyCall
	origVerify := h.service.verifyPassword
	h.service.verifyPassword = func(password, encodedHash string) bool {
		calls = append(calls, verifyCall{password: password, hash: encodedHash})
		return origVerify(password, encodedHash)
	}

	_, wrongPwdErr := h.service.Login(ctx, dto.LoginRequest{
		Email:    "hanna@example.com",
		Password: "WrongPassword123!",
	}, "127.0.0.1")

	_, unknownEmailErr := h.service.Login(ctx, dto.LoginRequest{
		Email:    "nobody@example.com",
		Password: "WrongPassword123!",
	}, "127.0.0.1")

	h.service.verifyPassword = origVerify

	if len(calls) != 2 {
		t.Fatalf("expected 2 bcrypt verifications (known wrong-pwd + unknown dummy), got %d", len(calls))
	}
	storedUser, ok := h.store.getUser(created.ID)
	if !ok {
		t.Fatal("missing stored user")
	}
	if calls[0].hash != storedUser.PasswordHash {
		t.Fatalf("expected wrong-password attempt to verify stored hash")
	}
	if calls[1].hash != dummyPasswordHash {
		t.Fatalf("expected unknown-email attempt to verify dummyPasswordHash")
	}

	assertDomainErrorCode(t, wrongPwdErr, domain.ErrUnauthorized, "INVALID_CREDENTIALS")
	assertDomainErrorCode(t, unknownEmailErr, domain.ErrUnauthorized, "INVALID_CREDENTIALS")
	if wrongPwdErr.Error() != unknownEmailErr.Error() {
		t.Fatalf("anti-enumeration mismatch: wrongPwd=%q unknownEmail=%q", wrongPwdErr.Error(), unknownEmailErr.Error())
	}

	// Invalid email format fails with validation error consistent with DTO.
	_, invalidEmailErr := h.service.Login(ctx, dto.LoginRequest{
		Email:    "not-an-email",
		Password: "ValidPassword123!",
	}, "127.0.0.1")
	assertDomainErrorCode(t, invalidEmailErr, domain.ErrValidation, "INVALID_EMAIL")

	// Deactivated user login fails with 403 Forbidden and creates no token.
	tokensBefore := len(h.store.tokensByUser(created.ID))
	h.store.setUserActive(created.ID, false)
	_, deactErr := h.service.Login(ctx, dto.LoginRequest{
		Email:    "hanna@example.com",
		Password: "ValidPassword123!",
	}, "127.0.0.1")
	assertDomainErrorCode(t, deactErr, domain.ErrForbidden, "ACCOUNT_DEACTIVATED")
	if len(h.store.tokensByUser(created.ID)) != tokensBefore {
		t.Fatal("deactivated user must not receive a new refresh token")
	}
}

func TestAuthServiceRefreshRotationReuseDetectionAndRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("rotation, replay commits revocation + audit, and unrelated family stays active", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		user, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Meron Girma",
			Email:    "meron@example.com",
			Password: "ValidPassword123!",
			Role:     models.RoleOrganizer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Register failed: %v", err)
		}

		// Two independent login sessions (distinct families).
		sess1, err := h.service.Login(ctx, dto.LoginRequest{Email: "meron@example.com", Password: "ValidPassword123!"}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Login 1 failed: %v", err)
		}
		sess2, err := h.service.Login(ctx, dto.LoginRequest{Email: "meron@example.com", Password: "ValidPassword123!"}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Login 2 failed: %v", err)
		}

		tokenRepo := &memRefreshTokenRepo{store: h.store}
		firstRec, err := tokenRepo.GetByHash(ctx, utils.HashRefreshToken(sess1.RawRefreshToken))
		if err != nil {
			t.Fatalf("load first refresh token: %v", err)
		}
		unrelatedRec, err := tokenRepo.GetByHash(ctx, utils.HashRefreshToken(sess2.RawRefreshToken))
		if err != nil {
			t.Fatalf("load unrelated refresh token: %v", err)
		}

		// Seed an extra active token in family 1 to verify family-wide revocation on replay.
		extraSibling := &models.RefreshToken{
			UserID:    user.ID,
			FamilyID:  firstRec.FamilyID,
			TokenHash: utils.HashRefreshToken("extra-sibling-raw"),
			ExpiresAt: h.currentTime().Add(7 * 24 * time.Hour),
		}
		if err := tokenRepo.Create(ctx, extraSibling); err != nil {
			t.Fatalf("create sibling token: %v", err)
		}

		// Normal rotation of sess1.
		h.advance(5 * time.Minute)
		rotatedRes, err := h.service.Refresh(ctx, sess1.RawRefreshToken, "127.0.0.1")
		if err != nil {
			t.Fatalf("Refresh failed: %v", err)
		}
		if rotatedRes.RawRefreshToken == "" || rotatedRes.RawRefreshToken == sess1.RawRefreshToken {
			t.Fatal("expected rotated refresh token to differ from original")
		}

		// 1. Initial token must be marked used & revoked with ROTATED.
		afterFirst, _ := tokenRepo.GetByHash(ctx, utils.HashRefreshToken(sess1.RawRefreshToken))
		if afterFirst.UsedAt == nil || afterFirst.RevokedAt == nil || afterFirst.RevokeReason == nil || *afterFirst.RevokeReason != models.RevokeReasonRotated {
			t.Fatalf("expected initial token marked rotated, got %+v", afterFirst)
		}

		// 2. Child token must belong to the same FamilyID and reference parent.
		childRec, err := tokenRepo.GetByHash(ctx, utils.HashRefreshToken(rotatedRes.RawRefreshToken))
		if err != nil {
			t.Fatalf("load child token: %v", err)
		}
		if childRec.FamilyID != firstRec.FamilyID || childRec.ParentTokenID == nil || *childRec.ParentTokenID != firstRec.ID {
			t.Fatalf("unexpected child lineage: child=%+v parent=%s", childRec, firstRec.ID)
		}

		// 3. Replaying rotated first token returns ErrUnauthorized while committing revocation + audit.
		h.advance(1 * time.Minute)
		_, replayErr := h.service.Refresh(ctx, sess1.RawRefreshToken, "198.51.100.7")
		assertDomainErrorCode(t, replayErr, domain.ErrUnauthorized, "REFRESH_TOKEN_REUSE_DETECTED")

		// 4. Every active token in compromised family (child + extraSibling) is now revoked.
		for _, tok := range h.store.tokensByFamily(firstRec.FamilyID) {
			if tok.RevokedAt == nil || tok.RevokeReason == nil {
				t.Fatalf("expected all tokens in compromised family revoked, got %+v", tok)
			}
			if tok.ID != firstRec.ID && *tok.RevokeReason != models.RevokeReasonReuseDetected {
				t.Fatalf("expected REUSE_DETECTED on compromised family token %s, got %q", tok.ID, *tok.RevokeReason)
			}
		}

		// 5-6. Audit event persisted with expected user, entity, IP, and JSON details.
		var reuseAudit *models.AuditLog
		for _, a := range h.store.audits() {
			if a.Action == "REFRESH_TOKEN_REUSE_DETECTED" {
				cp := a
				reuseAudit = &cp
			}
		}
		if reuseAudit == nil {
			t.Fatalf("expected REFRESH_TOKEN_REUSE_DETECTED audit event, got %v", h.store.auditActions())
		}
		if reuseAudit.UserID == nil || *reuseAudit.UserID != user.ID ||
			reuseAudit.EntityType != "refresh_token" ||
			reuseAudit.EntityID == nil || *reuseAudit.EntityID != firstRec.ID ||
			reuseAudit.IPAddress == nil || *reuseAudit.IPAddress != "198.51.100.7" {
			t.Fatalf("unexpected reuse audit metadata: %+v", reuseAudit)
		}
		var details map[string]string
		if err := json.Unmarshal(reuseAudit.Details, &details); err != nil {
			t.Fatalf("unmarshal reuse audit details: %v", err)
		}
		if details["family_id"] != firstRec.FamilyID.String() || details["replayed_token"] != firstRec.ID.String() {
			t.Fatalf("unexpected reuse audit details: %+v", details)
		}

		// 7. Unrelated family remains active and refreshes normally.
		stillUnrevoked, _ := tokenRepo.GetByHash(ctx, unrelatedRec.TokenHash)
		if stillUnrevoked.RevokedAt != nil {
			t.Fatalf("expected unrelated family token active, got %+v", stillUnrevoked)
		}
		if _, err := h.service.Refresh(ctx, sess2.RawRefreshToken, "127.0.0.1"); err != nil {
			t.Fatalf("expected unrelated session refresh to succeed, got %v", err)
		}

		// 8. Using revoked child token fails with REFRESH_TOKEN_EXPIRED_OR_REVOKED (not duplicate reuse detection).
		auditCountBefore := len(h.store.audits())
		_, childErr := h.service.Refresh(ctx, rotatedRes.RawRefreshToken, "127.0.0.1")
		assertDomainErrorCode(t, childErr, domain.ErrUnauthorized, "REFRESH_TOKEN_EXPIRED_OR_REVOKED")
		if len(h.store.audits()) != auditCountBefore {
			t.Fatal("revoked non-rotated child token must not emit another reuse audit")
		}
	})

	t.Run("expired and logout-revoked tokens cannot be rotated", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		_, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Expiry Tester",
			Email:    "expiry@example.com",
			Password: "ValidPassword123!",
			Role:     models.RoleCustomer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Register failed: %v", err)
		}

		sessLogout, err := h.service.Login(ctx, dto.LoginRequest{Email: "expiry@example.com", Password: "ValidPassword123!"}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Login 1 failed: %v", err)
		}
		sessExpiry, err := h.service.Login(ctx, dto.LoginRequest{Email: "expiry@example.com", Password: "ValidPassword123!"}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Login 2 failed: %v", err)
		}

		if err := h.service.Logout(ctx, sessLogout.RawRefreshToken, nil, "127.0.0.1"); err != nil {
			t.Fatalf("Logout failed: %v", err)
		}
		_, logoutRefreshErr := h.service.Refresh(ctx, sessLogout.RawRefreshToken, "127.0.0.1")
		assertDomainErrorCode(t, logoutRefreshErr, domain.ErrUnauthorized, "REFRESH_TOKEN_EXPIRED_OR_REVOKED")

		// Advance clock to exact TTL boundary (7 days) -> expired.
		h.advance(7 * 24 * time.Hour)
		_, expiredErr := h.service.Refresh(ctx, sessExpiry.RawRefreshToken, "127.0.0.1")
		assertDomainErrorCode(t, expiredErr, domain.ErrUnauthorized, "REFRESH_TOKEN_EXPIRED_OR_REVOKED")
	})

	t.Run("inactive user refresh revokes family and rejects with Forbidden", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		user, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Inactive Refresh",
			Email:    "inactive-refresh@example.com",
			Password: "ValidPassword123!",
			Role:     models.RoleCustomer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		sess, err := h.service.Login(ctx, dto.LoginRequest{Email: "inactive-refresh@example.com", Password: "ValidPassword123!"}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Login failed: %v", err)
		}

		h.store.setUserActive(user.ID, false)
		_, err = h.service.Refresh(ctx, sess.RawRefreshToken, "127.0.0.1")
		assertDomainErrorCode(t, err, domain.ErrForbidden, "ACCOUNT_DEACTIVATED")

		toks := h.store.tokensByUser(user.ID)
		if len(toks) != 1 || toks[0].RevokedAt == nil || toks[0].RevokeReason == nil || *toks[0].RevokeReason != models.RevokeReasonUserDeactivated {
			t.Fatalf("expected token family revoked with USER_DEACTIVATED, got %+v", toks)
		}
	})

	t.Run("genuine transaction errors roll back rotation and reuse-detection mutations", func(t *testing.T) {
		t.Parallel()
		h := newAuthTestHarness(t)

		user, err := h.service.Register(ctx, dto.RegisterRequest{
			FullName: "Rollback Tester",
			Email:    "rollback@example.com",
			Password: "ValidPassword123!",
			Role:     models.RoleCustomer,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		sess, err := h.service.Login(ctx, dto.LoginRequest{Email: "rollback@example.com", Password: "ValidPassword123!"}, "127.0.0.1")
		if err != nil {
			t.Fatalf("Login failed: %v", err)
		}

		// Failure during rotation Create -> MarkRotated must roll back.
		origTokenRepo := h.service.tokenRepo
		h.service.tokenRepo = &failingCreateTokenRepo{
			RefreshTokenRepository: origTokenRepo,
			failAfter:              0,
			err:                    errors.New("db write failed"),
		}
		if _, err := h.service.Refresh(ctx, sess.RawRefreshToken, "127.0.0.1"); err == nil {
			t.Fatal("expected rotation failure")
		}
		h.service.tokenRepo = origTokenRepo

		tokAfterFail, err := origTokenRepo.GetByHash(ctx, utils.HashRefreshToken(sess.RawRefreshToken))
		if err != nil || tokAfterFail.UsedAt != nil || tokAfterFail.RevokedAt != nil {
			t.Fatalf("expected MarkRotated rolled back on tx error, got tok=%+v err=%v", tokAfterFail, err)
		}

		// Perform valid rotation so next replay triggers reuse detection, then fail audit write.
		rotated, err := h.service.Refresh(ctx, sess.RawRefreshToken, "127.0.0.1")
		if err != nil {
			t.Fatalf("valid Refresh failed: %v", err)
		}
		origAuditRepo := h.service.auditRepo
		h.service.auditRepo = &failingAuditRepo{err: errors.New("audit insert failed")}
		if _, err := h.service.Refresh(ctx, sess.RawRefreshToken, "127.0.0.1"); err == nil {
			t.Fatal("expected reuse detection tx error when audit write fails")
		}
		h.service.auditRepo = origAuditRepo

		// Child token must NOT be revoked because reuse-detection tx rolled back!
		childAfterRollback, err := origTokenRepo.GetByHash(ctx, utils.HashRefreshToken(rotated.RawRefreshToken))
		if err != nil || childAfterRollback.RevokedAt != nil {
			t.Fatalf("expected child token revocation rolled back on tx error, got %+v err=%v", childAfterRollback, err)
		}
		_ = user
	})
}

func TestAuthServiceLogout(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	h := newAuthTestHarness(t)
	userA, err := h.service.Register(ctx, dto.RegisterRequest{
		FullName: "User Alpha",
		Email:    "alpha@example.com",
		Password: "Password123!",
		Role:     models.RoleCustomer,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Register A: %v", err)
	}
	userB, err := h.service.Register(ctx, dto.RegisterRequest{
		FullName: "User Beta",
		Email:    "beta@example.com",
		Password: "Password123!",
		Role:     models.RoleCustomer,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Register B: %v", err)
	}

	sessA1, err := h.service.Login(ctx, dto.LoginRequest{Email: "alpha@example.com", Password: "Password123!"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login A1: %v", err)
	}
	sessA2, err := h.service.Login(ctx, dto.LoginRequest{Email: "alpha@example.com", Password: "Password123!"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login A2: %v", err)
	}
	sessB, err := h.service.Login(ctx, dto.LoginRequest{Email: "beta@example.com", Password: "Password123!"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login B: %v", err)
	}

	// Cross-user token presentation must reject without revoking user B's session or logging audit.
	auditsBefore := len(h.store.audits())
	err = h.service.Logout(ctx, sessB.RawRefreshToken, &userA.ID, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrForbidden, "REFRESH_TOKEN_FORBIDDEN")
	if len(h.store.audits()) != auditsBefore {
		t.Fatal("cross-user logout rejection must not write an audit log")
	}
	if toksB := h.store.tokensByUser(userB.ID); len(toksB) != 1 || toksB[0].RevokedAt != nil {
		t.Fatalf("cross-user logout must not revoke user B token, got %+v", toksB)
	}

	// Missing both token and actor fails with ErrUnauthorized.
	if err := h.service.Logout(ctx, "", nil, "127.0.0.1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized with empty token and nil actor, got %v", err)
	}
	// Unknown token without actor fails with ErrUnauthorized.
	if err := h.service.Logout(ctx, "unknown-token-value", nil, "127.0.0.1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized with unknown token and nil actor, got %v", err)
	}

	// Single-session logout revokes only sessA1's family; sessA2 and sessB remain active.
	if err := h.service.Logout(ctx, sessA1.RawRefreshToken, &userA.ID, "10.0.0.1"); err != nil {
		t.Fatalf("Logout sessA1: %v", err)
	}
	if _, err := h.service.Refresh(ctx, sessA1.RawRefreshToken, "127.0.0.1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected logged-out sessA1 to fail refresh, got %v", err)
	}

	// Repeated logout on the same token succeeds idempotently without disturbing sessA2.
	if err := h.service.Logout(ctx, sessA1.RawRefreshToken, nil, "10.0.0.1"); err != nil {
		t.Fatalf("repeated Logout sessA1 failed: %v", err)
	}

	// Actor-only logout (no cookie) logs USER_LOGGED_OUT without revoking sessA2.
	if err := h.service.Logout(ctx, "", &userA.ID, "10.0.0.1"); err != nil {
		t.Fatalf("actor-only Logout failed: %v", err)
	}

	if _, err := h.service.Refresh(ctx, sessA2.RawRefreshToken, "127.0.0.1"); err != nil {
		t.Fatalf("expected independent sessA2 to remain active, got %v", err)
	}
	if _, err := h.service.Refresh(ctx, sessB.RawRefreshToken, "127.0.0.1"); err != nil {
		t.Fatalf("expected userB session to remain active, got %v", err)
	}
	_ = userB
}

func TestAuthServiceGetMeAndUpdateMePasswordInvalidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	h := newAuthTestHarness(t)
	user, err := h.service.Register(ctx, dto.RegisterRequest{
		FullName: "Yonatan Alemu",
		Email:    "yonatan@example.com",
		Password: "OldPassword123!",
		Role:     models.RoleCustomer,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	otherUser, err := h.service.Register(ctx, dto.RegisterRequest{
		FullName: "Other User",
		Email:    "other@example.com",
		Password: "OtherPassword123!",
		Role:     models.RoleCustomer,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Register other failed: %v", err)
	}

	// GetMe validation & behavior
	if _, err := h.service.GetMe(ctx, uuid.Nil); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for nil userID, got %v", err)
	}
	if _, err := h.service.GetMe(ctx, uuid.New()); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for unknown userID, got %v", err)
	}
	me, err := h.service.GetMe(ctx, user.ID)
	if err != nil || me.ID != user.ID {
		t.Fatalf("GetMe failed: me=%+v err=%v", me, err)
	}

	sess1, err := h.service.Login(ctx, dto.LoginRequest{Email: "yonatan@example.com", Password: "OldPassword123!"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login 1 failed: %v", err)
	}
	sess2, err := h.service.Login(ctx, dto.LoginRequest{Email: "yonatan@example.com", Password: "OldPassword123!"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login 2 failed: %v", err)
	}
	otherSess, err := h.service.Login(ctx, dto.LoginRequest{Email: "other@example.com", Password: "OtherPassword123!"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login other failed: %v", err)
	}

	// Validation: current_password without new_password (alone and with full_name) must reject.
	oldPwd := "OldPassword123!"
	newName := "Yonatan Updated"
	_, err = h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{CurrentPassword: &oldPwd}, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrValidation, "NEW_PASSWORD_REQUIRED")
	_, err = h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{FullName: &newName, CurrentPassword: &oldPwd}, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrValidation, "NEW_PASSWORD_REQUIRED")

	// Validation: new_password without current_password must reject.
	newPwd := "BrandNewPassword123!"
	emptyPwd := ""
	_, err = h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{NewPassword: &newPwd}, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrValidation, "CURRENT_PASSWORD_REQUIRED")
	_, err = h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{CurrentPassword: &emptyPwd, NewPassword: &newPwd}, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrValidation, "CURRENT_PASSWORD_REQUIRED")

	// Validation: empty update must reject.
	_, err = h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{}, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrValidation, "EMPTY_UPDATE")

	// Wrong current password (even with full_name provided) must NOT mutate name, hash, token_version, or sessions.
	beforeUser, _ := h.store.getUser(user.ID)
	auditsBefore := len(h.store.audits())
	wrongPwd := "WrongCurrent123!"
	_, err = h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{
		FullName:        &newName,
		CurrentPassword: &wrongPwd,
		NewPassword:     &newPwd,
	}, "127.0.0.1")
	assertDomainErrorCode(t, err, domain.ErrUnauthorized, "INVALID_CURRENT_PASSWORD")

	afterWrongUser, _ := h.store.getUser(user.ID)
	if afterWrongUser.FullName != beforeUser.FullName ||
		afterWrongUser.PasswordHash != beforeUser.PasswordHash ||
		afterWrongUser.TokenVersion != 1 {
		t.Fatalf("wrong current password mutated user state: %+v", afterWrongUser)
	}
	if len(h.store.audits()) != auditsBefore {
		t.Fatal("wrong current password must not emit an audit log")
	}
	for _, tok := range h.store.tokensByUser(user.ID) {
		if tok.RevokedAt != nil {
			t.Fatalf("wrong current password must not revoke active session %+v", tok)
		}
	}

	// Profile-only update preserves token_version and active sessions.
	emptyPhone := "   "
	profileRes, err := h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{
		FullName: &newName,
		Phone:    &emptyPhone,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("profile-only UpdateMe failed: %v", err)
	}
	if profileRes.FullName != newName || profileRes.Phone != nil {
		t.Fatalf("unexpected profile update result: %+v", profileRes)
	}
	afterProfile, _ := h.store.getUser(user.ID)
	if afterProfile.TokenVersion != 1 {
		t.Fatalf("profile-only update must preserve TokenVersion=1, got %d", afterProfile.TokenVersion)
	}

	// Successful password change updates hash, bumps token_version 1 -> 2, revokes all user sessions, leaves other user untouched.
	updated, err := h.service.UpdateMe(ctx, user.ID, dto.UpdateMeRequest{
		CurrentPassword: &oldPwd,
		NewPassword:     &newPwd,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("UpdateMe password change failed: %v", err)
	}
	if updated.ID != user.ID {
		t.Fatalf("unexpected user ID: %s", updated.ID)
	}

	afterPwd, _ := h.store.getUser(user.ID)
	if afterPwd.PasswordHash == beforeUser.PasswordHash || afterPwd.TokenVersion != 2 {
		t.Fatalf("expected updated password hash and TokenVersion=2, got tv=%d", afterPwd.TokenVersion)
	}
	for _, tok := range h.store.tokensByUser(user.ID) {
		if tok.RevokedAt == nil || tok.RevokeReason == nil || *tok.RevokeReason != models.RevokeReasonPasswordChanged {
			t.Fatalf("expected all user tokens revoked with PASSWORD_CHANGED, got %+v", tok)
		}
	}

	// Audit log contains USER_PASSWORD_CHANGED and never leaks passwords.
	foundPwdAudit := false
	for _, a := range h.store.audits() {
		if strings.Contains(string(a.Details), oldPwd) || strings.Contains(string(a.Details), newPwd) {
			t.Fatal("raw passwords must never appear in audit logs")
		}
		if a.Action == "USER_PASSWORD_CHANGED" && a.UserID != nil && *a.UserID == user.ID {
			foundPwdAudit = true
		}
	}
	if !foundPwdAudit {
		t.Fatalf("expected USER_PASSWORD_CHANGED audit log, got %v", h.store.auditActions())
	}

	// Old password fails Login; new password succeeds with tv=2.
	_, oldLoginErr := h.service.Login(ctx, dto.LoginRequest{Email: "yonatan@example.com", Password: oldPwd}, "127.0.0.1")
	assertDomainErrorCode(t, oldLoginErr, domain.ErrUnauthorized, "INVALID_CREDENTIALS")

	newLogin, err := h.service.Login(ctx, dto.LoginRequest{Email: "yonatan@example.com", Password: newPwd}, "127.0.0.1")
	if err != nil {
		t.Fatalf("Login with new password failed: %v", err)
	}
	claims, err := h.jwtMgr.ParseAccessToken(newLogin.Response.AccessToken)
	if err != nil || claims.TokenVersion != 2 {
		t.Fatalf("expected new JWT with TokenVersion=2, got claims=%+v err=%v", claims, err)
	}

	// Pre-change refresh tokens from both families are unusable; other user's session remains active.
	for _, oldTok := range []string{sess1.RawRefreshToken, sess2.RawRefreshToken} {
		_, rErr := h.service.Refresh(ctx, oldTok, "127.0.0.1")
		assertDomainErrorCode(t, rErr, domain.ErrUnauthorized, "REFRESH_TOKEN_EXPIRED_OR_REVOKED")
	}
	if _, err := h.service.Refresh(ctx, otherSess.RawRefreshToken, "127.0.0.1"); err != nil {
		t.Fatalf("expected unrelated user session to remain active, got %v", err)
	}
	_ = otherUser
}

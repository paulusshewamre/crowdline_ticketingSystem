package utils

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

const testJWTSecret = "0123456789abcdef0123456789abcdef"

func newTestJWTManager(t *testing.T, secret string, ttl time.Duration, clock func() time.Time) *JWTManager {
	t.Helper()

	mgr, err := NewJWTManager(secret, ttl)
	if err != nil {
		t.Fatalf("NewJWTManager failed: %v", err)
	}
	if clock != nil {
		mgr.now = clock
	}
	return mgr
}

func signTestHS256Token(t *testing.T, secret string, claims AccessTokenClaims) string {
	t.Helper()

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign HS256 test token: %v", err)
	}
	return signed
}

func TestNewJWTManagerValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		secret string
		ttl    time.Duration
	}{
		{name: "empty secret", secret: "", ttl: 15 * time.Minute},
		{name: "whitespace-only secret", secret: strings.Repeat(" ", MinJWTSecretBytes), ttl: 15 * time.Minute},
		{name: "leading whitespace secret", secret: " " + testJWTSecret, ttl: 15 * time.Minute},
		{name: "trailing whitespace secret", secret: testJWTSecret + "\t", ttl: 15 * time.Minute},
		{name: "short secret", secret: "too-short", ttl: 15 * time.Minute},
		{name: "31-byte secret", secret: strings.Repeat("a", MinJWTSecretBytes-1), ttl: 15 * time.Minute},
		{name: "zero ttl", secret: testJWTSecret, ttl: 0},
		{name: "negative ttl", secret: testJWTSecret, ttl: -1 * time.Minute},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := NewJWTManager(tc.secret, tc.ttl); err == nil {
				t.Fatalf("expected NewJWTManager to reject %s", tc.name)
			}
		})
	}

	t.Run("valid secret and ttl", func(t *testing.T) {
		t.Parallel()
		mgr := newTestJWTManager(t, testJWTSecret, 15*time.Minute, nil)
		if mgr == nil {
			t.Fatal("expected non-nil JWTManager")
		}
	})
}

func TestJWTManagerSignAndParse(t *testing.T) {
	t.Parallel()

	baseTime := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	now := baseTime

	mgr := newTestJWTManager(t, testJWTSecret, 15*time.Minute, func() time.Time { return now })

	userID := uuid.New()
	tokenStr, err := mgr.GenerateAccessToken(userID, models.RoleOrganizer, 3)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	claims, err := mgr.ParseAccessToken(tokenStr)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if claims.UserID != userID {
		t.Fatalf("expected UserID %s, got %s", userID, claims.UserID)
	}
	if claims.Role != models.RoleOrganizer {
		t.Fatalf("expected Role ORGANIZER, got %s", claims.Role)
	}
	if claims.TokenVersion != 3 {
		t.Fatalf("expected TokenVersion 3, got %d", claims.TokenVersion)
	}
	if claims.IssuedAt == nil || !claims.IssuedAt.Time.Equal(baseTime) {
		t.Fatalf("expected IssuedAt %v, got %v", baseTime, claims.IssuedAt)
	}
	if claims.ExpiresAt == nil || !claims.ExpiresAt.Time.Equal(baseTime.Add(15*time.Minute)) {
		t.Fatalf("expected ExpiresAt %v, got %v", baseTime.Add(15*time.Minute), claims.ExpiresAt)
	}

	// Just before 15-minute TTL -> still valid
	now = baseTime.Add(14*time.Minute + 59*time.Second)
	if _, err := mgr.ParseAccessToken(tokenStr); err != nil {
		t.Fatalf("expected token to remain valid 1s before expiry, got %v", err)
	}

	// At exact 15-minute boundary -> expired, must reject with ErrUnauthorized
	now = baseTime.Add(15 * time.Minute)
	if _, err := mgr.ParseAccessToken(tokenStr); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized at exact expiry boundary, got %v", err)
	}

	// Past 15-minute TTL -> must reject with ErrUnauthorized
	now = baseTime.Add(16 * time.Minute)
	if _, err := mgr.ParseAccessToken(tokenStr); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for expired token, got %v", err)
	}
}

func TestJWTManagerGenerateAccessTokenValidation(t *testing.T) {
	t.Parallel()

	baseTime := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	mgr := newTestJWTManager(t, testJWTSecret, 15*time.Minute, func() time.Time { return baseTime })

	validID := uuid.New()
	cases := []struct {
		name         string
		userID       uuid.UUID
		role         models.UserRole
		tokenVersion int
	}{
		{name: "nil uuid", userID: uuid.Nil, role: models.RoleCustomer, tokenVersion: 1},
		{name: "empty role", userID: validID, role: "", tokenVersion: 1},
		{name: "unknown role", userID: validID, role: models.UserRole("SUPERADMIN"), tokenVersion: 1},
		{name: "token version zero", userID: validID, role: models.RoleCustomer, tokenVersion: 0},
		{name: "negative token version", userID: validID, role: models.RoleCustomer, tokenVersion: -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := mgr.GenerateAccessToken(tc.userID, tc.role, tc.tokenVersion); err == nil {
				t.Fatalf("expected GenerateAccessToken to reject %s", tc.name)
			}
		})
	}
}

func TestJWTManagerRejectsInvalidTokens(t *testing.T) {
	t.Parallel()

	baseTime := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	fixedClock := func() time.Time { return baseTime }

	mgr := newTestJWTManager(t, testJWTSecret, 15*time.Minute, fixedClock)
	otherMgr := newTestJWTManager(t, "fedcba9876543210fedcba9876543210", 15*time.Minute, fixedClock)

	userID := uuid.New()
	wrongSecretToken, err := otherMgr.GenerateAccessToken(userID, models.RoleCustomer, 1)
	if err != nil {
		t.Fatalf("generate wrong-secret token: %v", err)
	}

	validIssuedAt := jwt.NewNumericDate(baseTime)
	validExpiresAt := jwt.NewNumericDate(baseTime.Add(15 * time.Minute))

	baseValidClaims := AccessTokenClaims{
		Role:         models.RoleAdmin,
		TokenVersion: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  validIssuedAt,
			ExpiresAt: validExpiresAt,
		},
	}

	// Unsigned (alg=none) token with otherwise valid claims
	noneToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, baseValidClaims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign alg=none token: %v", err)
	}

	// RS256-signed token with otherwise valid claims
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	rs256Token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, baseValidClaims).SignedString(rsaKey)
	if err != nil {
		t.Fatalf("sign RS256 token: %v", err)
	}

	// HS512-signed token with otherwise valid claims
	hs512Token, err := jwt.NewWithClaims(jwt.SigningMethodHS512, baseValidClaims).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign HS512 token: %v", err)
	}

	cases := []struct {
		name  string
		token string
	}{
		{name: "empty string", token: ""},
		{name: "whitespace string", token: "   "},
		{name: "malformed string", token: "not.a.jwt"},
		{name: "wrong signing secret", token: wrongSecretToken},
		{name: "alg=none rejected", token: noneToken},
		{name: "RS256 rejected", token: rs256Token},
		{name: "HS512 rejected", token: hs512Token},
		{
			name: "missing subject",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "malformed UUID subject",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   "not-a-valid-uuid",
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "nil UUID subject",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   uuid.Nil.String(),
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "invalid role",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.UserRole("SUPERADMIN"),
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "empty role",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         "",
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "missing iat",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "future iat",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					IssuedAt:  jwt.NewNumericDate(baseTime.Add(1 * time.Minute)),
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "missing expiration",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:  userID.String(),
					IssuedAt: validIssuedAt,
				},
			}),
		},
		{
			name: "expired token",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 1,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					IssuedAt:  jwt.NewNumericDate(baseTime.Add(-20 * time.Minute)),
					ExpiresAt: jwt.NewNumericDate(baseTime.Add(-5 * time.Minute)),
				},
			}),
		},
		{
			name: "tv=0 rejected",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: 0,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
		{
			name: "negative tv rejected",
			token: signTestHS256Token(t, testJWTSecret, AccessTokenClaims{
				Role:         models.RoleCustomer,
				TokenVersion: -2,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject:   userID.String(),
					IssuedAt:  validIssuedAt,
					ExpiresAt: validExpiresAt,
				},
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := mgr.ParseAccessToken(tc.token); !errors.Is(err, domain.ErrUnauthorized) {
				t.Fatalf("expected ErrUnauthorized for %s, got %v", tc.name, err)
			}
		})
	}
}

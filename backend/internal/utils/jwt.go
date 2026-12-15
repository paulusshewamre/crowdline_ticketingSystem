package utils

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

const MinJWTSecretBytes = 32

// AccessTokenClaims represents the signed payload of a Crowdline access JWT (FR-01, §16).
type AccessTokenClaims struct {
	UserID       uuid.UUID       `json:"-"`
	Role         models.UserRole `json:"role"`
	TokenVersion int             `json:"tv"`
	jwt.RegisteredClaims
}

// JWTManager signs and verifies short-lived HS256 JWT access tokens.
type JWTManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewJWTManager constructs a JWTManager after validating secret strength and TTL.
func NewJWTManager(secret string, ttl time.Duration) (*JWTManager, error) {
	if secret != strings.TrimSpace(secret) {
		return nil, fmt.Errorf("JWT secret must not have leading or trailing whitespace")
	}
	if len(secret) < MinJWTSecretBytes {
		return nil, fmt.Errorf("JWT secret must be at least %d bytes", MinJWTSecretBytes)
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("JWT TTL must be greater than zero")
	}

	return &JWTManager{
		secret: []byte(secret),
		ttl:    ttl,
		now:    time.Now,
	}, nil
}

// GenerateAccessToken issues a signed HS256 JWT embedding sub, role, tv, iat, and exp.
func (m *JWTManager) GenerateAccessToken(userID uuid.UUID, role models.UserRole, tokenVersion int) (string, error) {
	if userID == uuid.Nil {
		return "", fmt.Errorf("user ID cannot be nil")
	}
	if !role.IsValid() {
		return "", fmt.Errorf("invalid user role %q", role)
	}
	if tokenVersion < 1 {
		return "", fmt.Errorf("token version must be >= 1, got %d", tokenVersion)
	}

	issuedAt := m.now().UTC()
	claims := AccessTokenClaims{
		UserID:       userID,
		Role:         role,
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(m.ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}

	return signed, nil
}

// ParseAccessToken verifies an HS256 JWT and validates its subject, role, issued-at, expiration, and token version.
func (m *JWTManager) ParseAccessToken(tokenString string) (*AccessTokenClaims, error) {
	if strings.TrimSpace(tokenString) == "" {
		return nil, domain.ErrUnauthorized
	}

	claims := &AccessTokenClaims{}
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) {
			if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, errors.New("unexpected signing algorithm")
			}
			return m.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil || token == nil || !token.Valid {
		return nil, domain.ErrUnauthorized
	}

	if claims.IssuedAt == nil || claims.IssuedAt.Time.IsZero() {
		return nil, domain.ErrUnauthorized
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil || userID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if !claims.Role.IsValid() || claims.TokenVersion < 1 {
		return nil, domain.ErrUnauthorized
	}

	claims.UserID = userID
	return claims, nil
}

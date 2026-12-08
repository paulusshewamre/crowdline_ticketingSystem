package utils

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

const RefreshTokenByteLength = 32

// GenerateRefreshToken creates a 32-byte cryptographically random opaque token
// (base64url-encoded without padding) alongside its hex-encoded SHA-256 digest (FR-01, §16).
func GenerateRefreshToken() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, RefreshTokenByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate random refresh token: %w", err)
	}

	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash = HashRefreshToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashRefreshToken computes the lowercase hex SHA-256 digest of a raw refresh token.
// Returns an empty string if rawToken is blank.
func HashRefreshToken(rawToken string) string {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

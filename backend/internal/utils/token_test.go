package utils

import (
	"encoding/base64"
	"testing"
)

func TestGenerateAndHashRefreshToken(t *testing.T) {
	t.Parallel()

	raw1, hash1, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	decoded, err := base64.RawURLEncoding.DecodeString(raw1)
	if err != nil {
		t.Fatalf("raw token is not valid base64url: %v", err)
	}
	if len(decoded) != RefreshTokenByteLength {
		t.Fatalf("expected %d decoded bytes, got %d", RefreshTokenByteLength, len(decoded))
	}

	if len(hash1) != 64 {
		t.Fatalf("expected 64-char hex SHA-256 digest, got %d chars (%q)", len(hash1), hash1)
	}
	if got := HashRefreshToken(raw1); got != hash1 {
		t.Fatalf("expected deterministic hash %q, got %q", hash1, got)
	}

	raw2, hash2, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("second GenerateRefreshToken failed: %v", err)
	}
	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("expected distinct tokens across consecutive calls")
	}

	if got := HashRefreshToken("   "); got != "" {
		t.Fatalf("expected empty hash for blank token, got %q", got)
	}
}

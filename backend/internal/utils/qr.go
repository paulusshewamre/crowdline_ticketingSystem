package utils

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

type hmacKeyEntry struct {
	version string
	secret  []byte
}

// QRSigner signs and verifies versioned ticket QR payloads using HMAC-SHA256.
// Format: v<version>.<ticket_number>.<base64url_raw_hmac>
type QRSigner struct {
	active hmacKeyEntry
	keys   []hmacKeyEntry
}

// NewQRSigner parses a comma-separated list of unique `version:secret` entries (e.g. "v1:sec1,v2:sec2").
// Duplicate versions are rejected. The first entry acts as the active signing key; all entries remain
// valid for verifying payloads matching their version tag.
func NewQRSigner(rawSecrets string) (*QRSigner, error) {
	parts := strings.Split(rawSecrets, ",")
	entries := make([]hmacKeyEntry, 0, len(parts))
	seenVersions := make(map[string]struct{}, len(parts))

	for _, raw := range parts {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		idx := strings.IndexByte(item, ':')
		if idx <= 0 {
			return nil, fmt.Errorf("invalid QR HMAC secret entry; expected version:secret")
		}
		version := strings.TrimSpace(item[:idx])
		secret := strings.TrimSpace(item[idx+1:])
		if version == "" || strings.Contains(version, ".") || secret == "" {
			return nil, fmt.Errorf("invalid QR HMAC secret version or secret")
		}
		if _, exists := seenVersions[version]; exists {
			return nil, fmt.Errorf("duplicate QR HMAC secret version %q", version)
		}
		seenVersions[version] = struct{}{}
		entries = append(entries, hmacKeyEntry{
			version: version,
			secret:  []byte(secret),
		})
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("at least one valid QR HMAC secret is required")
	}

	return &QRSigner{
		active: entries[0],
		keys:   entries,
	}, nil
}

// SignTicketQR generates a signed QR payload and its hex-encoded SHA-256 token hash.
func (s *QRSigner) SignTicketQR(ticketNumber string) (payload string, tokenHash string, err error) {
	if s == nil || len(s.keys) == 0 {
		return "", "", fmt.Errorf("QR signer is not initialized")
	}
	trimmed := strings.TrimSpace(ticketNumber)
	if trimmed == "" || strings.Contains(trimmed, ".") {
		return "", "", fmt.Errorf("invalid ticket number for QR signing")
	}

	mac := hmac.New(sha256.New, s.active.secret)
	mac.Write([]byte(s.active.version + "." + trimmed))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	payload = s.active.version + "." + trimmed + "." + sig
	sum := sha256.Sum256([]byte(payload))
	tokenHash = hex.EncodeToString(sum[:])
	return payload, tokenHash, nil
}

// VerifyTicketQR looks up the configured key matching the payload's version prefix and verifies
// the HMAC-SHA256 signature in constant time using hmac.Equal.
func (s *QRSigner) VerifyTicketQR(payload string) (string, bool) {
	if s == nil || len(s.keys) == 0 {
		return "", false
	}
	trimmed := strings.TrimSpace(payload)
	firstDot := strings.IndexByte(trimmed, '.')
	lastDot := strings.LastIndexByte(trimmed, '.')
	if firstDot <= 0 || lastDot <= firstDot+1 || lastDot >= len(trimmed)-1 {
		return "", false
	}

	version := trimmed[:firstDot]
	ticketNumber := trimmed[firstDot+1 : lastDot]
	providedSig, err := base64.RawURLEncoding.DecodeString(trimmed[lastDot+1:])
	if err != nil {
		return "", false
	}

	for _, entry := range s.keys {
		if entry.version != version {
			continue
		}
		mac := hmac.New(sha256.New, entry.secret)
		mac.Write([]byte(version + "." + ticketNumber))
		expectedSig := mac.Sum(nil)
		if hmac.Equal(providedSig, expectedSig) {
			return ticketNumber, true
		}
	}

	return "", false
}

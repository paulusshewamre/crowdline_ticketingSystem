package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func randomHexUpper(numBytes int) (string, error) {
	if numBytes <= 0 {
		return "", fmt.Errorf("numBytes must be positive")
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}
	return strings.ToUpper(hex.EncodeToString(buf)), nil
}

// GenerateOrderNumber returns a non-sequential order reference with 64-bit random entropy
// (e.g. ORD-2026-A1B2C3D4E5F60718).
func GenerateOrderNumber(now time.Time) (string, error) {
	suffix, err := randomHexUpper(8)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ORD-%04d-%s", now.UTC().Year(), suffix), nil
}

// GeneratePaymentReference returns a non-sequential payment reference with 64-bit random entropy
// (e.g. PAY-2026-A1B2C3D4E5F60718).
func GeneratePaymentReference(now time.Time) (string, error) {
	suffix, err := randomHexUpper(8)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("PAY-%04d-%s", now.UTC().Year(), suffix), nil
}

// GenerateTicketNumber returns a non-sequential ticket code (e.g. TKT-A1B2C3D4E5F6).
func GenerateTicketNumber() (string, error) {
	suffix, err := randomHexUpper(6)
	if err != nil {
		return "", err
	}
	return "TKT-" + suffix, nil
}

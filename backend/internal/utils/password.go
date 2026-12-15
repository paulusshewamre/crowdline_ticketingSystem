package utils

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"crowdline/backend/internal/domain"
)

const (
	MinPasswordBytes  = 8
	MaxPasswordBytes  = 72
	MinBcryptCost     = 12
	DefaultBcryptCost = 12
)

// ValidatePasswordLength checks that password is between 8 and 72 UTF-8 bytes (FR-01, DEC-27).
func ValidatePasswordLength(password string) error {
	byteLen := len(password)
	if byteLen < MinPasswordBytes || byteLen > MaxPasswordBytes {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_PASSWORD_LENGTH",
			fmt.Sprintf("Password must be between %d and %d bytes", MinPasswordBytes, MaxPasswordBytes),
			map[string]any{
				"field":     "password",
				"min_bytes": MinPasswordBytes,
				"max_bytes": MaxPasswordBytes,
			},
		)
	}
	return nil
}

// HashPassword validates length and hashes the password using bcrypt at DefaultBcryptCost (12).
func HashPassword(password string) (string, error) {
	return HashPasswordWithCost(password, DefaultBcryptCost)
}

// HashPasswordWithCost validates length and hashes the password using bcrypt with cost >= 12.
func HashPasswordWithCost(password string, cost int) (string, error) {
	if err := ValidatePasswordLength(password); err != nil {
		return "", err
	}
	if cost < MinBcryptCost {
		return "", fmt.Errorf("bcrypt cost %d is below minimum allowed cost %d", cost, MinBcryptCost)
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hashed), nil
}

// VerifyPassword compares a plaintext password against a stored bcrypt hash.
func VerifyPassword(password, encodedHash string) bool {
	if encodedHash == "" || len(password) == 0 || len(password) > MaxPasswordBytes {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(encodedHash), []byte(password)) == nil
}

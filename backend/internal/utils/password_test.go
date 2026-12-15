package utils

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"crowdline/backend/internal/domain"
)

func TestValidatePasswordLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{
			name:     "rejects empty password",
			password: "",
			wantErr:  true,
		},
		{
			name:     "rejects 7-byte ASCII password",
			password: "1234567",
			wantErr:  true,
		},
		{
			name:     "accepts exact 8-byte ASCII password",
			password: "12345678",
			wantErr:  false,
		},
		{
			name:     "accepts exact 72-byte ASCII password",
			password: strings.Repeat("a", 72),
			wantErr:  false,
		},
		{
			name:     "rejects 73-byte ASCII password",
			password: strings.Repeat("a", 73),
			wantErr:  true,
		},
		{
			name:     "accepts 24 3-byte UTF-8 runes (72 bytes)",
			password: strings.Repeat("ሀ", 24),
			wantErr:  false,
		},
		{
			name:     "rejects 25 3-byte UTF-8 runes (75 bytes > 72B limit)",
			password: strings.Repeat("ሀ", 25),
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := ValidatePasswordLength(tc.password)
			if tc.wantErr {
				if !errors.Is(err, domain.ErrValidation) {
					t.Fatalf("expected domain.ErrValidation for %d-byte password, got %v", len(tc.password), err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected valid password (%d bytes), got error: %v", len(tc.password), err)
			}
		})
	}
}

func TestHashAndVerifyPassword(t *testing.T) {
	t.Parallel()

	password := "CorrectHorseBatteryStaple!"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("inspect bcrypt cost: %v", err)
	}
	if cost < MinBcryptCost {
		t.Fatalf("expected bcrypt cost >= %d, got %d", MinBcryptCost, cost)
	}

	if !VerifyPassword(password, hash) {
		t.Fatal("expected VerifyPassword to return true for matching password")
	}
	if VerifyPassword("WrongPassword123!", hash) {
		t.Fatal("expected VerifyPassword to return false for wrong password")
	}
	if VerifyPassword(password, "") {
		t.Fatal("expected VerifyPassword to return false for empty hash")
	}

	if _, err := HashPasswordWithCost(password, 10); err == nil {
		t.Fatal("expected HashPasswordWithCost to reject cost < 12")
	}
}

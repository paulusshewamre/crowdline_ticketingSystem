package dto

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

const MaxCommissionRulesPage = 100000

type CreateCommissionRuleRequest struct {
	ScopeType   string  `json:"scope_type" binding:"required"`
	OrganizerID *string `json:"organizer_id,omitempty"`
	EventID     *string `json:"event_id,omitempty"`
	Rate        string  `json:"rate" binding:"required"`
}

type UpdateCommissionRuleRequest struct {
	Rate     *string `json:"rate,omitempty"`
	IsActive *bool   `json:"is_active,omitempty"`
}

type CommissionRuleResponse struct {
	ID          uuid.UUID                  `json:"id"`
	ScopeType   models.CommissionScopeType `json:"scope_type"`
	OrganizerID *uuid.UUID                 `json:"organizer_id,omitempty"`
	EventID     *uuid.UUID                 `json:"event_id,omitempty"`
	TargetName  string                     `json:"target_name"`
	Rate        string                     `json:"rate"`
	IsActive    bool                       `json:"is_active"`
	CreatedBy   *uuid.UUID                 `json:"created_by,omitempty"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`
}

// ParseRateString validates a decimal percentage string in [0.00, 100.00]
// with at most 2 decimal places and returns basis points, canonical "0.00" string, and error.
func ParseRateString(raw string) (int64, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, "", fmt.Errorf("rate is required")
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		return 0, "", fmt.Errorf("rate must be a non-negative decimal between 0.00 and 100.00")
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, "", fmt.Errorf("rate has invalid decimal format")
	}

	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil || whole < 0 {
		return 0, "", fmt.Errorf("rate whole part is invalid")
	}

	fracStr := ""
	if len(parts) == 2 {
		fracStr = parts[1]
		if len(fracStr) > 2 {
			return 0, "", fmt.Errorf("rate supports at most 2 decimal places")
		}
		for i := 0; i < len(fracStr); i++ {
			if fracStr[i] < '0' || fracStr[i] > '9' {
				return 0, "", fmt.Errorf("rate fractional digits must be numeric")
			}
		}
	}

	for len(fracStr) < 2 {
		fracStr += "0"
	}
	frac, err := strconv.ParseInt(fracStr, 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("rate fractional part is invalid")
	}

	bps := whole*100 + frac
	if bps < 0 || bps > 10000 {
		return 0, "", fmt.Errorf("rate must be between 0.00 and 100.00")
	}

	formatted := fmt.Sprintf("%d.%02d", bps/100, bps%100)
	return bps, formatted, nil
}

// ParseRateBasisPoints parses a decimal percentage string in [0.00, 100.00] into basis points (0..10000).
func ParseRateBasisPoints(raw string) (int64, error) {
	bps, _, err := ParseRateString(raw)
	return bps, err
}

// FormatBasisPointsRate formats basis points (e.g. 525) into a canonical 2-decimal percentage string ("5.25").
func FormatBasisPointsRate(bps int64) string {
	if bps < 0 {
		bps = 0
	}
	if bps > 10000 {
		bps = 10000
	}
	return fmt.Sprintf("%d.%02d", bps/100, bps%100)
}

// ComputeCommissionCents computes half-up rounded commission minor units and organizer net minor units.
func ComputeCommissionCents(grossCents, rateBps int64) (commissionCents int64, netCents int64, err error) {
	if grossCents < 0 {
		return 0, 0, fmt.Errorf("gross amount cannot be negative")
	}
	if rateBps < 0 || rateBps > 10000 {
		return 0, 0, fmt.Errorf("commission rate basis points out of range")
	}
	// Half-up division by 10000 (100% = 10000 bps)
	num := grossCents * rateBps
	commissionCents = (num + 5000) / 10000
	if commissionCents > grossCents {
		commissionCents = grossCents
	}
	netCents = grossCents - commissionCents
	return commissionCents, netCents, nil
}

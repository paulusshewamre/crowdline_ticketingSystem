package dto

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// ParseRateBasisPoints parses a percentage rate string (e.g. "0.00", "5.25", "100.00")
// into basis points in [0, 10000] without float64 precision loss.
func ParseRateBasisPoints(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("commission rate is required")
	}
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, fmt.Errorf("commission rate must be non-negative")
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid commission rate format")
	}

	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	for _, r := range wholeStr {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid commission rate digits")
		}
	}

	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid commission rate integer part: %w", err)
	}

	fracStr := ""
	if len(parts) == 2 {
		fracStr = parts[1]
		if len(fracStr) > 2 {
			return 0, fmt.Errorf("commission rate supports at most 2 decimal places")
		}
		for _, r := range fracStr {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("invalid commission rate fractional digits")
			}
		}
	}

	paddedFrac := (fracStr + "00")[:2]
	fracPctCents, err := strconv.ParseInt(paddedFrac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid commission rate fraction: %w", err)
	}

	// 1 percentage point = 100 basis points (0.01% = 1 bp).
	bps := whole*100 + fracPctCents
	if bps < 0 || bps > 10000 {
		return 0, fmt.Errorf("commission rate must be between 0.00 and 100.00")
	}
	return bps, nil
}

// FormatBasisPointsRate formats basis points (e.g. 525 -> "5.25") for NUMERIC(5,2) persistence.
func FormatBasisPointsRate(bps int64) string {
	if bps < 0 {
		bps = 0
	}
	if bps > 10000 {
		bps = 10000
	}
	whole := bps / 100
	rem := bps % 100
	return fmt.Sprintf("%d.%02d", whole, rem)
}

// ComputeCommissionCents calculates commission and organizer net amounts in integer minor units
// using overflow-safe arithmetic and half-up rounding so commissionCents + netCents == grossCents.
func ComputeCommissionCents(grossCents int64, rateBps int64) (commissionCents int64, netCents int64, err error) {
	if grossCents < 0 {
		return 0, 0, fmt.Errorf("gross amount must be non-negative")
	}
	if rateBps < 0 || rateBps > 10000 {
		return 0, 0, fmt.Errorf("commission rate basis points must be between 0 and 10000")
	}

	// Overflow-safe exact numerator: grossCents * rateBps in big.Int, divided by 10000
	// with half-up rounding (remainder * 2 >= 10000).
	num := new(big.Int).Mul(big.NewInt(grossCents), big.NewInt(rateBps))
	denom := big.NewInt(10000)
	quot, rem := new(big.Int).QuoRem(num, denom, new(big.Int))

	twiceRem := new(big.Int).Lsh(rem, 1)
	if twiceRem.Cmp(denom) >= 0 {
		quot.Add(quot, big.NewInt(1))
	}

	if !quot.IsInt64() {
		return 0, 0, fmt.Errorf("commission calculation overflowed int64")
	}

	commissionCents = quot.Int64()
	netCents = grossCents - commissionCents
	return commissionCents, netCents, nil
}

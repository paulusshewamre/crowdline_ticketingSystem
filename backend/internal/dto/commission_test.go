package dto

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCommissionMath(t *testing.T) {
	// Zero commission
	commZero, netZero, err := ComputeCommissionCents(150000, 0)
	require.NoError(t, err)
	require.Equal(t, int64(0), commZero)
	require.Equal(t, int64(150000), netZero)
	require.Equal(t, int64(150000), commZero+netZero)

	// 100% commission (10000 bps)
	commFull, netFull, err := ComputeCommissionCents(150000, 10000)
	require.NoError(t, err)
	require.Equal(t, int64(150000), commFull)
	require.Equal(t, int64(0), netFull)
	require.Equal(t, int64(150000), commFull+netFull)

	// Maximum valid rate string ("100.00")
	maxBps, err := ParseRateBasisPoints("100.00")
	require.NoError(t, err)
	require.Equal(t, int64(10000), maxBps)
	require.Equal(t, "100.00", FormatBasisPointsRate(maxBps))

	// Fractional rate parsing & half-up rounding
	bps, err := ParseRateBasisPoints("7.5")
	require.NoError(t, err)
	require.Equal(t, int64(750), bps)
	require.Equal(t, "7.50", FormatBasisPointsRate(bps))

	// Half-up rounding: 101 minor units * 500 bps -> 5.05 -> 5 cents
	comm, net, err := ComputeCommissionCents(101, 500)
	require.NoError(t, err)
	require.Equal(t, int64(5), comm)
	require.Equal(t, int64(96), net)
	require.Equal(t, int64(101), comm+net)

	// Half-up tie-breaker: 100 minor units * 250 bps -> 2.5 -> 3 cents
	comm2, net2, err := ComputeCommissionCents(100, 250)
	require.NoError(t, err)
	require.Equal(t, int64(3), comm2)
	require.Equal(t, int64(97), net2)
	require.Equal(t, int64(100), comm2+net2)

	// Overflow-safe large amount calculation (math.MaxInt64 with 5% rate)
	largeComm, largeNet, err := ComputeCommissionCents(math.MaxInt64, 500)
	require.NoError(t, err)
	require.Equal(t, int64(math.MaxInt64), largeComm+largeNet)

	// Invalid decimal formats & out-of-range rates
	_, err = ParseRateBasisPoints("5.555")
	require.Error(t, err)
	_, err = ParseRateBasisPoints("100.01")
	require.Error(t, err)
	_, err = ParseRateBasisPoints("-1.00")
	require.Error(t, err)
	_, _, err = ComputeCommissionCents(-10, 500)
	require.Error(t, err)
	_, _, err = ComputeCommissionCents(1000, -1)
	require.Error(t, err)
	_, _, err = ComputeCommissionCents(1000, 10001)
	require.Error(t, err)
}

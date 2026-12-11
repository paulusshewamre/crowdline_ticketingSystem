package utils

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReferenceGenerators(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 40, 0, 0, time.UTC)

	ord1, err := GenerateOrderNumber(now)
	require.NoError(t, err)
	ord2, err := GenerateOrderNumber(now)
	require.NoError(t, err)
	require.Regexp(t, `^ORD-2026-[0-9A-F]{16}$`, ord1)
	require.NotEqual(t, ord1, ord2)

	pay1, err := GeneratePaymentReference(now)
	require.NoError(t, err)
	require.Regexp(t, `^PAY-2026-[0-9A-F]{16}$`, pay1)

	tkt1, err := GenerateTicketNumber()
	require.NoError(t, err)
	require.Regexp(t, `^TKT-[0-9A-F]{12}$`, tkt1)
}

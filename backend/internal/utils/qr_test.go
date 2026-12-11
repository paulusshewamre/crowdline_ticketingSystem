package utils

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQRSignerSignAndVerify(t *testing.T) {
	signer, err := NewQRSigner("v1:secret-one-for-tests,v2:secret-two-for-tests")
	require.NoError(t, err)

	payload, hash, err := signer.SignTicketQR("TKT-ABCDEF123456")
	require.NoError(t, err)
	require.NotEmpty(t, payload)
	require.Len(t, hash, 64)

	ticketNum, ok := signer.VerifyTicketQR(payload)
	require.True(t, ok)
	require.Equal(t, "TKT-ABCDEF123456", ticketNum)

	// Reject duplicate versions
	_, err = NewQRSigner("v1:first-secret,v1:second-secret")
	require.Error(t, err)

	// Reject empty and malformed payloads
	for _, bad := range []string{"", "   ", "invalid", "v1.onlytwo", ".TKT-123.sig", "v1..sig", "v1.TKT-123."} {
		_, ok = signer.VerifyTicketQR(bad)
		require.False(t, ok, "expected malformed payload %q to fail", bad)
	}

	// Reject unknown key version
	_, ok = signer.VerifyTicketQR("v99.TKT-ABCDEF123456.dGVzdHNpZw")
	require.False(t, ok)

	// Reject invalid base64 signature
	parts := strings.Split(payload, ".")
	require.Len(t, parts, 3)
	_, ok = signer.VerifyTicketQR(parts[0] + "." + parts[1] + ".***not-base64***")
	require.False(t, ok)

	// Tampered signature must fail constant-time check
	tampered := payload[:len(payload)-1] + "A"
	if tampered == payload {
		tampered = payload[:len(payload)-1] + "B"
	}
	_, ok = signer.VerifyTicketQR(tampered)
	require.False(t, ok)

	// Tampering with ticket number must fail signature check
	tamperedTicket := parts[0] + ".TKT-999999999999." + parts[2]
	_, ok = signer.VerifyTicketQR(tamperedTicket)
	require.False(t, ok)

	// Old key version remains verifiable during rotation
	oldSigner, err := NewQRSigner("v0:legacy-secret")
	require.NoError(t, err)
	oldPayload, _, err := oldSigner.SignTicketQR("TKT-LEGACY000001")
	require.NoError(t, err)

	rotatedSigner, err := NewQRSigner("v1:new-active-secret,v0:legacy-secret")
	require.NoError(t, err)
	rotTicket, ok := rotatedSigner.VerifyTicketQR(oldPayload)
	require.True(t, ok)
	require.Equal(t, "TKT-LEGACY000001", rotTicket)
}

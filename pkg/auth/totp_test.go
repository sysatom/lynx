package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestValidateTOTP_AcceptsCurrentWindow(t *testing.T) {
	secret, url, err := GenerateTOTPSecret("Lynx", "owner")
	require.NoError(t, err)
	require.Contains(t, url, "otpauth://totp/")
	// Brute force is not needed: compute via Validate against freshly generated HOTP for now-window.
	code := currentCode(t, secret)
	require.True(t, ValidateTOTP(secret, code))
}

func currentCode(t *testing.T, secret string) string {
	t.Helper()
	key, err := decodeB32(secret)
	require.NoError(t, err)
	return hotp(key, time.Now().Unix()/30)
}

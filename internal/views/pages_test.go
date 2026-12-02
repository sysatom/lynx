package views

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetupPage_RendersOperableStepsNotRawJSON(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, SetupPage("csrf-token").Render(context.Background(), &buf))
	html := buf.String()

	for _, id := range []string{
		`id="setup-form"`,
		`id="password-confirm"`,
		`id="setup-error"`,
		`id="setup-result"`,
		`id="totp-secret"`,
		`id="otpauth-link"`,
		`id="recovery-codes"`,
		`id="ingest-token"`,
		`id="saved-confirm"`,
		`id="setup-finish"`,
	} {
		require.Contains(t, html, id)
	}
	require.Contains(t, html, "Go to sign in")
	require.NotContains(t, html, `id="out"`)
	require.NotContains(t, html, "<pre")
}

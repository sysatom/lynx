package pages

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
		`id="totp-qr"`,
		`id="totp-verify-code"`,
		`id="totp-verify-btn"`,
		`id="totp-verify-ok"`,
		`id="totp-secret"`,
		`id="otpauth-link"`,
		`id="recovery-codes"`,
		`id="ingest-token"`,
		`id="saved-confirm"`,
		`id="setup-finish"`,
	} {
		require.Contains(t, html, id)
	}
	require.Contains(t, html, "/static/js/qrcode.js")
	require.Contains(t, html, "Go to sign in")
	require.NotContains(t, html, `id="out"`)
	require.NotContains(t, html, "<pre")
}

func TestLoginPage_ShowsSetupLinkOnlyBeforeSetup(t *testing.T) {
	var before bytes.Buffer
	require.NoError(t, LoginPage("", true).Render(context.Background(), &before))
	require.Contains(t, before.String(), `href="/app/setup"`)
	require.Contains(t, before.String(), "First-time setup")

	var after bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &after))
	require.NotContains(t, after.String(), "/app/setup")
	require.NotContains(t, after.String(), "First-time setup")
}

func TestLoginPage_SubmitsAsFormWithInlineError(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<form id="login-form"`)
	require.Contains(t, html, `id="login-error"`)
	require.Contains(t, html, `id="login-submit"`)
	require.Contains(t, html, `autocomplete="current-password"`)
	require.Contains(t, html, `autocomplete="one-time-code"`)
}

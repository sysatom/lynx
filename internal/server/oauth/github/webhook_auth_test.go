package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/pkg/config"
)

func signGitHubWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestHandleGitHubWebhook_RequiresSecretAndValidSignature(t *testing.T) {
	cfg := config.Default()
	cfg.Connectors.GitHub.Enabled = true
	h := New(cfg.Connectors.GitHub, nil, nil, nil, oauth.IngestHooks{})
	app := fiber.New()
	app.Post("/api/v1/oauth/github/webhook", h.Webhook)

	post := func(event, sig, body string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/github/webhook", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-GitHub-Event", event)
		if sig != "" {
			req.Header.Set("X-Hub-Signature-256", sig)
		}
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp
	}

	body := `{"zen":"test"}`
	resp := post("ping", "sha256=00", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "webhook secret not configured")

	h.cfg.WebhookSecret = "gh-secret"
	resp = post("ping", "", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	resp = post("ping", "sha256="+strings.Repeat("00", 32), body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	resp = post("ping", signGitHubWebhook("gh-secret", []byte(body)), body)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	_ = resp.Body.Close()

	h.cfg.Enabled = false
	resp = post("ping", signGitHubWebhook("gh-secret", []byte(body)), body)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()
}

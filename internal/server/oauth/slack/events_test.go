package slack

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/pkg/config"
)

func signSlackRequest(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("v0:" + timestamp + ":"))
	_, _ = mac.Write(body)
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

func TestSlackSignatureValid(t *testing.T) {
	secret := "slack-secret"
	body := []byte(`{"type":"url_verification","challenge":"abc"}`)
	now := time.Unix(1_700_000_000, 0).UTC()
	ts := strconv.FormatInt(now.Unix(), 10)
	sig := signSlackRequest(secret, ts, body)

	require.True(t, slackSignatureValid(secret, ts, sig, body, now))
	require.False(t, slackSignatureValid("", ts, sig, body, now))
	require.False(t, slackSignatureValid(secret, ts, "", body, now))
	require.False(t, slackSignatureValid(secret, ts, "v0="+strings.Repeat("00", 32), body, now))
	require.False(t, slackSignatureValid(secret, strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10), signSlackRequest(secret, strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10), body), body, now))
	require.False(t, slackSignatureValid(secret, "not-a-number", sig, body, now))
}

func TestHandleSlackEvents_RequiresSecretSignatureAndChallenge(t *testing.T) {
	cfg := config.Default()
	cfg.Connectors.Slack.Enabled = true
	h := New(cfg.Connectors.Slack, nil, nil, nil, oauth.IngestHooks{})
	app := fiber.New()
	app.Post("/api/v1/oauth/slack/webhook", h.Events)

	post := func(ts, sig, body string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/slack/webhook", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if ts != "" {
			req.Header.Set("X-Slack-Request-Timestamp", ts)
		}
		if sig != "" {
			req.Header.Set("X-Slack-Signature", sig)
		}
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp
	}

	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	body := `{"type":"url_verification","challenge":"3eZbrw1aBm2rZgRNFdxV2595E9CY3gmdALWMmHkvFXO7tYXAYM8P"}`

	resp := post(ts, "v0=00", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "signing secret not configured")

	h.cfg.SigningSecret = "slack-secret"
	resp = post(ts, "", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	resp = post(ts, "v0="+strings.Repeat("00", 32), body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	stale := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	resp = post(stale, signSlackRequest("slack-secret", stale, []byte(body)), body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	resp = post(ts, signSlackRequest("slack-secret", ts, []byte(body)), body)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	raw, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), `"challenge":"3eZbrw1aBm2rZgRNFdxV2595E9CY3gmdALWMmHkvFXO7tYXAYM8P"`)

	unmapped := `{"type":"event_callback","event_id":"EvX","event":{"type":"app_home_opened","user":"U1"}}`
	resp = post(ts, signSlackRequest("slack-secret", ts, []byte(unmapped)), unmapped)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	_ = resp.Body.Close()

	h.cfg.Enabled = false
	resp = post(ts, signSlackRequest("slack-secret", ts, []byte(body)), body)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()
}

func TestHandleSlackStartAndCallback_State(t *testing.T) {
	cfg := config.Default()
	h := New(cfg.Connectors.Slack, nil, nil, nil, oauth.IngestHooks{})
	app := fiber.New()
	app.Get("/api/v1/oauth/slack/start", h.Start)
	app.Get("/api/v1/oauth/slack/callback", h.Callback)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/slack/start", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()

	h.cfg.Enabled = true
	h.cfg.ClientID = "slack-client"
	h.cfg.RedirectURL = "https://lynx.example.com/api/v1/oauth/slack/callback"

	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/slack/start", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	loc := resp.Header.Get("Location")
	require.Contains(t, loc, "https://slack.com/oauth/v2/authorize?")
	require.Contains(t, loc, "client_id=slack-client")
	require.Contains(t, loc, "scope=")
	require.Contains(t, loc, "app_mentions")
	require.Contains(t, loc, "redirect_uri=")
	var stateCookie string
	for _, c := range resp.Cookies() {
		if c.Name == slackOAuthStateCookie {
			stateCookie = c.Value
		}
	}
	require.NotEmpty(t, stateCookie)
	require.Contains(t, loc, "state="+stateCookie)
	_ = resp.Body.Close()

	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/slack/callback?state=wrong&code=abc", nil)
	req.AddCookie(&http.Cookie{Name: slackOAuthStateCookie, Value: stateCookie})
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "state mismatch")

	h.cfg.Enabled = false
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/slack/callback?state="+stateCookie+"&code=abc", nil)
	req.AddCookie(&http.Cookie{Name: slackOAuthStateCookie, Value: stateCookie})
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()
}

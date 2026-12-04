package trello

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/pkg/config"
)

func signTrelloWebhook(secret, callback string, body []byte) string {
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write(body)
	_, _ = mac.Write([]byte(callback))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestTrelloSignatureValid(t *testing.T) {
	secret := "app-secret"
	callback := "https://lynx.example.com/api/v1/oauth/trello/webhook"
	body := []byte(`{"action":{"id":"1"}}`)
	sig := signTrelloWebhook(secret, callback, body)
	require.True(t, trelloSignatureValid(secret, callback, sig, body))
	require.False(t, trelloSignatureValid("", callback, sig, body))
	require.False(t, trelloSignatureValid(secret, "", sig, body))
	require.False(t, trelloSignatureValid(secret, callback, "", body))
	require.False(t, trelloSignatureValid(secret, callback, "aaaa", body))
	require.False(t, trelloSignatureValid(secret, callback+"/", sig, body))
}

func TestHandleTrelloWebhook_RequiresSecretAndValidSignature(t *testing.T) {
	cfg := config.Default()
	cfg.Connectors.Trello.Enabled = true
	h := New(cfg.Connectors.Trello, nil, nil, nil, oauth.IngestHooks{})
	h.cfg.Enabled = true
	app := fiberAppTrello(h)
	callback := "https://lynx.example.com/api/v1/oauth/trello/webhook"
	body := `{"action":{"id":"act1","type":"addLabelToCard","data":{}}}`

	post := func(sig, raw string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/trello/webhook", strings.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("X-Trello-Webhook", sig)
		}
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp
	}

	resp := post("aaaa", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "webhook secret not configured")

	h.cfg.AppSecret = "app-secret"
	resp = post("aaaa", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	h.cfg.WebhookURL = callback
	resp = post("", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	resp = post("not-valid", body)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	resp = post(signTrelloWebhook("app-secret", callback, []byte(body)), body)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	head := httptest.NewRequest(http.MethodHead, "/api/v1/oauth/trello/webhook", nil)
	resp, err := app.Test(head)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	h.cfg.Enabled = false
	resp = post(signTrelloWebhook("app-secret", callback, []byte(body)), body)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()
}

func TestTrelloConfigTokenExpiration(t *testing.T) {
	require.Equal(t, "never", config.TrelloConfig{}.TokenExpiration())
	require.Equal(t, "30days", config.TrelloConfig{Expiration: "30days"}.TokenExpiration())
	require.Equal(t, "never", config.TrelloConfig{Expiration: "forever"}.TokenExpiration())
}

func TestTrelloIdentityFromMeta_ReadsOnlyPublicFields(t *testing.T) {
	ident := trelloIdentityFromMeta(map[string]any{
		"member_id": "mid", "username": "robin", "full_name": "Robin",
		"url": "https://trello.com/u/robin", "webhook_ids": []any{"wh1"},
		"access_token": "secret-token",
	})
	require.Equal(t, "mid", ident.MemberID)
	require.Equal(t, "robin", ident.Username)
	require.NotContains(t, ident.Meta(), "access_token")
	require.Equal(t, []string{"wh1"}, ident.WebhookIDs)
}

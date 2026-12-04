package trello

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/pkg/config"
)

func fiberAppTrello(h *Handler) *fiber.App {
	app := fiber.New()
	app.Get("/api/v1/oauth/trello/start", h.Start)
	app.Get("/api/v1/oauth/trello/callback", h.Callback)
	app.Head("/api/v1/oauth/trello/webhook", h.Webhook)
	app.Post("/api/v1/oauth/trello/webhook", h.Webhook)
	return app
}

func TestOAuth1PercentEncode(t *testing.T) {
	require.Equal(t, "https%3A%2F%2Flynx.example.com%2Fapi%2Fv1%2Foauth%2Ftrello%2Fcallback", oauth1PercentEncode("https://lynx.example.com/api/v1/oauth/trello/callback"))
	require.Equal(t, "abc-._~", oauth1PercentEncode("abc-._~"))
}

func TestOAuth1Signature_Stable(t *testing.T) {
	params := map[string]string{
		"oauth_consumer_key":     "key",
		"oauth_nonce":            "nonce",
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        "1700000000",
		"oauth_callback":         "https://lynx.example.com/api/v1/oauth/trello/callback",
		"oauth_version":          "1.0",
	}
	sig, err := oauth1Signature(http.MethodPost, "https://trello.com/1/OAuthGetRequestToken", "secret", "", params)
	require.NoError(t, err)
	// Recompute independently: same inputs must be stable across runs.
	sig2, err := oauth1Signature(http.MethodPost, "https://trello.com/1/OAuthGetRequestToken", "secret", "", params)
	require.NoError(t, err)
	require.Equal(t, sig, sig2)
	require.NotEmpty(t, sig)
	// Tampering the callback changes the signature.
	params["oauth_callback"] = "https://evil.example/cb"
	other, err := oauth1Signature(http.MethodPost, "https://trello.com/1/OAuthGetRequestToken", "secret", "", params)
	require.NoError(t, err)
	require.NotEqual(t, sig, other)
}

func TestTrelloOAuth1RequestAndAccessToken(t *testing.T) {
	var gotAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/request", func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		_, _ = w.Write([]byte("oauth_token=req-token&oauth_token_secret=req-secret&oauth_callback_confirmed=true"))
	})
	mux.HandleFunc("/access", func(w http.ResponseWriter, r *http.Request) {
		authz := r.Header.Get("Authorization")
		if !strings.Contains(authz, `oauth_token="req-token"`) || !strings.Contains(authz, `oauth_verifier="verifier"`) {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("oauth_token=access-token&oauth_token_secret=access-secret"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	origReq, origAuth, origAcc := trelloOAuthRequestTokenURL, trelloOAuthAuthorizeURL, trelloOAuthAccessTokenURL
	trelloOAuthRequestTokenURL = srv.URL + "/request"
	trelloOAuthAccessTokenURL = srv.URL + "/access"
	defer func() {
		trelloOAuthRequestTokenURL, trelloOAuthAuthorizeURL, trelloOAuthAccessTokenURL = origReq, origAuth, origAcc
	}()

	o := trelloOAuth1{ConsumerKey: "key", ConsumerSecret: "secret", Client: srv.Client(), now: func() time.Time { return time.Unix(1700000000, 0) }, nonce: func() string { return "nonce" }}
	req, err := o.RequestToken(context.Background(), "https://lynx.example.com/api/v1/oauth/trello/callback")
	require.NoError(t, err)
	require.Equal(t, "req-token", req.Token)
	require.Equal(t, "req-secret", req.Secret)
	require.Contains(t, gotAuth, "OAuth ")
	require.Contains(t, gotAuth, `oauth_consumer_key="key"`)

	acc, err := o.AccessToken(context.Background(), req, "verifier")
	require.NoError(t, err)
	require.Equal(t, "access-token", acc.Token)
	require.Equal(t, "access-secret", acc.Secret)

	u := trelloAuthorizeURL("req-token", "Lynx", "read", "never")
	require.Contains(t, u, "oauth_token=req-token")
	require.Contains(t, u, "scope=read")
	require.Contains(t, u, "expiration=never")
	require.Contains(t, u, "name=Lynx")
}

func TestTrelloAuthorizeURL_UsesOfficialHost(t *testing.T) {
	u := trelloAuthorizeURL("tok", "Lynx", "read", "never")
	require.Contains(t, u, "https://trello.com/1/OAuthAuthorizeToken?")
}

func TestHandleTrelloStartAndCallback_State(t *testing.T) {
	cfg := config.Default()
	h := New(cfg.Connectors.Trello, nil, nil, nil, oauth.IngestHooks{})
	app := fiberAppTrello(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/trello/start", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()

	h.cfg.Enabled = true
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/trello/callback?oauth_token=x&oauth_verifier=y", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "state mismatch")

	h.cfg.Enabled = false
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/trello/callback?oauth_token=x&oauth_verifier=y", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()
}

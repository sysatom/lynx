package server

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
	"github.com/sysatom/lynx/internal/views"
	"github.com/sysatom/lynx/pkg/config"
)

func defaultTrelloCfg() config.Config {
	cfg := config.Default()
	return cfg
}

func fiberAppTrello(a *App) *fiber.App {
	app := fiber.New()
	app.Get("/api/v1/oauth/trello/start", a.handleTrelloStart)
	app.Get("/api/v1/oauth/trello/callback", a.handleTrelloCallback)
	app.Head("/api/v1/oauth/trello/webhook", a.handleTrelloWebhook)
	app.Post("/api/v1/oauth/trello/webhook", a.handleTrelloWebhook)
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
	cfg := defaultTrelloCfg()
	a := &App{cfg: cfg}
	app := fiberAppTrello(a)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/trello/start", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()

	a.cfg.Connectors.Trello.Enabled = true
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/trello/callback?oauth_token=x&oauth_verifier=y", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "state mismatch")

	a.cfg.Connectors.Trello.Enabled = false
	req = httptest.NewRequest(http.MethodGet, "/api/v1/oauth/trello/callback?oauth_token=x&oauth_verifier=y", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_ = resp.Body.Close()
}

func TestBuildAppCards_TrelloUnavailableAndLinked(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	_, available, count := buildAppCards(config.Config{}, nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{}, views.TrelloConnectionData{}, now)
	require.Zero(t, count)
	card := findAppCard(available, "trello")
	require.Equal(t, "Disabled", card.StatusLabel)
	require.Equal(t, "trello", card.Kind)
	require.Contains(t, card.Setup, "app_secret")
	require.Contains(t, card.Setup, "webhook_url")

	_, available, count = buildAppCards(
		config.Config{Connectors: config.ConnectorsConfig{Trello: config.TrelloConfig{Enabled: true}}},
		nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{}, views.TrelloConnectionData{Enabled: true}, now,
	)
	require.Zero(t, count)
	card = findAppCard(available, "trello")
	require.Equal(t, "Not connected", card.StatusLabel)
	require.Empty(t, card.Setup)

	connected, _, count := buildAppCards(
		config.Config{Connectors: config.ConnectorsConfig{Trello: config.TrelloConfig{Enabled: true}}},
		nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{}, views.TrelloConnectionData{Enabled: true, Linked: true, Username: "robin", FullName: "Robin"}, now,
	)
	require.Equal(t, 1, count)
	card = findAppCard(connected, "trello")
	require.Equal(t, "Connected", card.StatusLabel)
	require.Equal(t, "robin", card.Trello.Username)
	require.Contains(t, card.EventsURL, "source=trello")
}

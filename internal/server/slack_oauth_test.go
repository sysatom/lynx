package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/views"
	"github.com/sysatom/lynx/pkg/config"
)

func TestSlackExchangeAccess_ParsesBotTokenAndTeam(t *testing.T) {
	var gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		_, _ = w.Write([]byte(`{"ok":true,"access_token":"xoxb-test-token","token_type":"bot","scope":"app_mentions:read,channels:history","bot_user_id":"U0BOT","app_id":"A0APP","team":{"name":"Homelab","id":"T9TEAM"}}`))
	}))
	defer srv.Close()

	tok, ident, err := slackExchangeAccess(context.Background(), srv.Client(), config.SlackConfig{
		ClientID: "cid", ClientSecret: "csecret", RedirectURL: "https://lynx.example.com/api/v1/oauth/slack/callback",
	}, "oauth-code", srv.URL)
	require.NoError(t, err)
	require.Equal(t, "xoxb-test-token", tok)
	require.Equal(t, "T9TEAM", ident.TeamID)
	require.Equal(t, "Homelab", ident.TeamName)
	require.Equal(t, "U0BOT", ident.BotUserID)
	require.Equal(t, "A0APP", ident.AppID)
	require.Equal(t, "application/x-www-form-urlencoded", gotCT)
	require.Contains(t, gotBody, "code=oauth-code")
	require.Contains(t, gotBody, "client_id=cid")
	require.NotContains(t, ident.Meta(), "access_token")
}

func TestSlackExchangeAccess_SlackError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_code"}`))
	}))
	defer srv.Close()
	_, _, err := slackExchangeAccess(context.Background(), srv.Client(), config.SlackConfig{ClientID: "cid"}, "bad", srv.URL)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid_code")
}

func TestSlackAuthTest_ReadsWorkspace(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"ok":true,"url":"https://homelab.slack.com/","team":"Homelab","user":"lynx","team_id":"T9TEAM","user_id":"U0BOT"}`))
	}))
	defer srv.Close()
	ident, err := slackAuthTest(context.Background(), srv.Client(), "xoxb-test-token", srv.URL)
	require.NoError(t, err)
	require.Equal(t, "Bearer xoxb-test-token", gotAuth)
	require.Equal(t, "T9TEAM", ident.TeamID)
	require.Equal(t, "Homelab", ident.TeamName)
	require.Equal(t, "https://homelab.slack.com/", ident.TeamURL)
	require.Equal(t, "U0BOT", ident.BotUserID)
}

func TestSlackIdentityFromMeta_ReadsOnlyPublicFields(t *testing.T) {
	ident := slackIdentityFromMeta(map[string]any{
		"team_id": "T1", "team_name": "Lab", "team_url": "https://lab.slack.com/",
		"bot_user_id": "U1", "app_id": "A1", "access_token": "xoxb-secret",
	})
	require.Equal(t, "T1", ident.TeamID)
	require.Equal(t, "Lab", ident.TeamName)
	require.Equal(t, "https://lab.slack.com/", ident.TeamURL)
	require.NotContains(t, ident.Meta(), "access_token")
}

func TestSlackConfigBotScopes(t *testing.T) {
	require.Equal(t, config.SlackDefaultBotScopes, config.SlackConfig{}.BotScopes())
	require.Equal(t, []string{"commands"}, config.SlackConfig{Scopes: []string{" ", "commands", ""}}.BotScopes())
}

func TestBuildAppCards_SlackUnavailableAndLinked(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	_, available, count := buildAppCards(config.Config{}, nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{}, views.TrelloConnectionData{}, now)
	require.Zero(t, count)
	slack := findAppCard(available, "slack")
	require.Equal(t, "Disabled", slack.StatusLabel)
	require.Equal(t, "slack", slack.Kind)
	require.Contains(t, slack.Setup, "signing_secret")
	require.Contains(t, slack.Setup, "client_id")

	_, available, count = buildAppCards(
		config.Config{Connectors: config.ConnectorsConfig{Slack: config.SlackConfig{Enabled: true}}},
		nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{Enabled: true}, views.TrelloConnectionData{}, now,
	)
	require.Zero(t, count)
	slack = findAppCard(available, "slack")
	require.Equal(t, "Not connected", slack.StatusLabel)
	require.Empty(t, slack.Setup)

	connected, _, count := buildAppCards(
		config.Config{Connectors: config.ConnectorsConfig{Slack: config.SlackConfig{Enabled: true}}},
		nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{Enabled: true, Linked: true, TeamName: "Homelab", TeamID: "T9TEAM"}, views.TrelloConnectionData{}, now,
	)
	require.Equal(t, 1, count)
	slack = findAppCard(connected, "slack")
	require.Equal(t, "Connected", slack.StatusLabel)
	require.Equal(t, "Homelab", slack.Slack.TeamName)
	require.Contains(t, slack.EventsURL, "source=slack")
}

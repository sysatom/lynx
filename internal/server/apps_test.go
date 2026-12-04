package server

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/store"
	views "github.com/sysatom/lynx/internal/views/pages"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
)

func TestAppCatalog_CoversConnectorsConfig(t *testing.T) {
	want := map[string]bool{}
	typ := reflect.TypeFor[config.ConnectorsConfig]()
	for field := range typ.Fields() {
		key := field.Tag.Get("yaml")
		require.NotEmpty(t, key)
		want[key] = true
	}

	categories := map[string]bool{}
	for _, cat := range appCategories {
		categories[cat.Key] = true
	}

	got := map[string]bool{}
	for _, entry := range appCatalog {
		require.False(t, got[entry.key], "duplicate catalog key %q", entry.key)
		got[entry.key] = true
		require.NotEmpty(t, entry.name, "catalog %q needs a display name", entry.key)
		require.NotEmpty(t, entry.description, "catalog %q needs a description", entry.key)
		require.True(t, categories[entry.category], "catalog %q uses unknown category %q", entry.key, entry.category)
		require.Contains(t, entry.setup, entry.key+":", "catalog %q setup must open its config block", entry.key)
		require.Contains(t, entry.setup, "enabled: true", "catalog %q setup must enable the connector", entry.key)
	}
	require.Equal(t, want, got)
}

func findAppCard(cards []views.AppCard, key string) views.AppCard {
	for _, c := range cards {
		if c.Key == key {
			return c
		}
	}
	return views.AppCard{}
}

func TestBuildAppCards_ClassifiesStatusesAndExporters(t *testing.T) {
	cfg := config.Config{Connectors: config.ConnectorsConfig{
		GitHub:    config.GitHubConfig{Enabled: true},
		Miniflux:  config.MinifluxConfig{ConnectorConfig: config.ConnectorConfig{Enabled: true}},
		Duplicati: config.DuplicatiConfig{ConnectorConfig: config.ConnectorConfig{Enabled: true}},
		Grafana:   config.GrafanaConfig{ConnectorConfig: config.ConnectorConfig{Enabled: true}},
	}}
	pollAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	successAt := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 2, 10, 1, 0, 0, time.UTC)
	states := []connector.State{
		{Name: "miniflux", LastSuccessAt: successAt},
		{Name: "duplicati", LastError: "dial failed [redacted]", LastPollAt: pollAt},
	}
	heartbeats := []store.IngestHeartbeatInfo{
		{Source: "docker", LastSeenAt: pollAt, LastAliveAt: now.Add(-30 * time.Second)},
		{Source: "miniflux", LastSeenAt: pollAt},
		{Source: "github", LastSeenAt: pollAt},
		{Source: "custom-exporter", LastSeenAt: pollAt, LastAliveAt: now.Add(-30 * time.Second)},
	}
	github := views.GitHubConnectionData{Enabled: true, Linked: true, Login: "octocat"}

	connected, available, count := buildAppCards(cfg, states, heartbeats, github, views.SlackConnectionData{}, views.TrelloConnectionData{}, now)

	// Enabled connectors (any sub-status), linked GitHub, and the two
	// live exporters; Navidrome/Transmission stay Available because
	// they are not enabled in this config.
	require.Equal(t, 6, count)
	require.Len(t, connected, 6)
	require.Equal(t, "Connected", findAppCard(connected, "miniflux").StatusLabel)
	require.Equal(t, successAt, findAppCard(connected, "miniflux").DetailAt)

	duplicati := findAppCard(connected, "duplicati")
	require.Equal(t, "Error", duplicati.StatusLabel)
	require.Equal(t, "dial failed [redacted]", duplicati.Error)
	require.Contains(t, duplicati.Setup, "enabled: true")
	require.Contains(t, findAppCard(connected, "miniflux").Setup, "miniflux:")

	require.Equal(t, "Starting", findAppCard(connected, "grafana").StatusLabel)
	require.Equal(t, "Connected", findAppCard(connected, "github").StatusLabel)

	// Heartbeats naming catalog apps fold into their connector/GitHub
	// cards; only unknown sources become exporter cards.
	docker := findAppCard(connected, "docker")
	require.Equal(t, "exporter", docker.Kind)
	require.Equal(t, "Docker exporter", docker.Name)
	require.Equal(t, "Connected", docker.StatusLabel)
	require.Equal(t, "Last alive", docker.DetailLabel)
	require.Equal(t, "exporter", findAppCard(connected, "custom-exporter").Kind)
	require.Equal(t, "connector", findAppCard(connected, "miniflux").Kind)
	require.Equal(t, "github", findAppCard(connected, "github").Kind)

	gitea := findAppCard(available, "gitea")
	require.Equal(t, "Not configured", gitea.StatusLabel)
	require.Contains(t, gitea.Setup, `repos: ["owner/repo"]`)
	require.Equal(t, "Not configured", findAppCard(available, "navidrome").StatusLabel)

	// Connected cards are ordered by display name.
	names := make([]string, 0, len(connected))
	for _, c := range connected {
		names = append(names, strings.ToLower(c.Name))
	}
	require.True(t, slices.IsSorted(names), "connected cards not sorted: %v", names)
}

func TestBuildAppCards_ExporterOfflineWithoutFreshAlive_Behavior(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	staleAlive := now.Add(-2 * time.Minute)
	seen := now.Add(-time.Hour)
	heartbeats := []store.IngestHeartbeatInfo{
		{Source: "docker", LastSeenAt: seen, LastAliveAt: staleAlive},
		{Source: "curl-only", LastSeenAt: seen},
	}

	connected, available, count := buildAppCards(config.Config{}, nil, heartbeats, views.GitHubConnectionData{}, views.SlackConnectionData{}, views.TrelloConnectionData{}, now)
	require.Zero(t, count)
	require.Empty(t, connected)

	docker := findAppCard(available, "docker")
	require.Equal(t, "Offline", docker.StatusLabel)
	require.Equal(t, "Last alive", docker.DetailLabel)
	require.Equal(t, staleAlive, docker.DetailAt)
	require.False(t, docker.Connected)

	curlOnly := findAppCard(available, "curl-only")
	require.Equal(t, "Offline", curlOnly.StatusLabel)
	require.Equal(t, "Last seen", curlOnly.DetailLabel)
	require.Equal(t, seen, curlOnly.DetailAt)
}

func TestBuildAppCards_GitHubUnavailableStates(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	_, available, count := buildAppCards(config.Config{}, nil, nil, views.GitHubConnectionData{}, views.SlackConnectionData{}, views.TrelloConnectionData{}, now)
	require.Zero(t, count)
	github := findAppCard(available, "github")
	require.Equal(t, "Disabled", github.StatusLabel)
	require.Contains(t, github.Setup, "client_id")

	_, available, count = buildAppCards(
		config.Config{Connectors: config.ConnectorsConfig{GitHub: config.GitHubConfig{Enabled: true}}},
		nil, nil, views.GitHubConnectionData{Enabled: true}, views.SlackConnectionData{}, views.TrelloConnectionData{}, now,
	)
	require.Zero(t, count)
	github = findAppCard(available, "github")
	require.Equal(t, "Not connected", github.StatusLabel)
	require.Empty(t, github.Setup)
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

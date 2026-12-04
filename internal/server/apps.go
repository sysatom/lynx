package server

import (
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/internal/store"
	views "github.com/sysatom/lynx/internal/views/pages"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
)

// exporterAliveFresh is how recent last_alive_at must be for an
// exporter card to show Connected (about three 30s CLI heartbeats).
const exporterAliveFresh = 90 * time.Second

// App catalog categories, in filter order on the Apps page.
const (
	appCategoryDeveloper  = "developer"
	appCategoryMonitoring = "monitoring"
	appCategoryMedia      = "media"
	appCategoryReading    = "reading"
	appCategoryAutomation = "automation"
	appCategoryFinance    = "finance"
	appCategoryAPI        = "api"
)

// appCategories lists the Apps page category filters.
var appCategories = []views.AppCategory{
	{Key: appCategoryDeveloper, Label: "Developer"},
	{Key: appCategoryMonitoring, Label: "Monitoring"},
	{Key: appCategoryMedia, Label: "Media & Downloads"},
	{Key: appCategoryReading, Label: "Reading & Notes"},
	{Key: appCategoryAutomation, Label: "Productivity & Automation"},
	{Key: appCategoryFinance, Label: "Finance & Backup"},
	{Key: appCategoryAPI, Label: "API & Exporters"},
}

type appCatalogEntry struct {
	key         string
	name        string
	description string
	category    string
	setup       string
	setupNote   string
}

// appCatalog is the static Apps directory: every built-in connector
// plus GitHub, Slack, and Trello. Display metadata lives here, not on the connector
// packages, so a connector that is not enabled (and therefore never
// constructed) can still be discovered. A test reflects over
// config.ConnectorsConfig and fails when an entry here is missing or
// stale. Setup snippets mirror docs/reference/config.yaml with the
// connector enabled; credentials stay ${VAR} placeholders.
var appCatalog = []appCatalogEntry{
	{
		key: "github", name: "GitHub", category: appCategoryDeveloper,
		description: "Repository events through webhooks, with an OAuth-linked identity.",
		setup: `  github:
    enabled: true
    client_id: "${LYNX_GITHUB_CLIENT_ID}"
    client_secret: "${LYNX_GITHUB_CLIENT_SECRET}"
    webhook_secret: "${LYNX_GITHUB_WEBHOOK_SECRET}"
    redirect_url: "https://lynx.example.com/api/v1/oauth/github/callback"`,
		setupNote: "Requires an HTTPS reverse proxy for the callback and webhook. The sealed OAuth token is used only to call GitHub's user API; it is never shown.",
	},
	{
		key: "slack", name: "Slack", category: appCategoryAutomation,
		description: "Workspace events through the Events API, with an OAuth-installed bot.",
		setup: `  slack:
    enabled: true
    client_id: "${LYNX_SLACK_CLIENT_ID}"
    client_secret: "${LYNX_SLACK_CLIENT_SECRET}"
    signing_secret: "${LYNX_SLACK_SIGNING_SECRET}"
    redirect_url: "https://lynx.example.com/api/v1/oauth/slack/callback"`,
		setupNote: "Requires an HTTPS reverse proxy for the OAuth callback and Events API request URL. The sealed bot token is used only to confirm the workspace via Slack's auth.test API; it is never shown.",
	},
	{
		key: "trello", name: "Trello", category: appCategoryAutomation,
		description: "Board events through webhooks, with an OAuth-linked account.",
		setup: `  trello:
    enabled: true
    api_key: "${LYNX_TRELLO_API_KEY}"
    app_secret: "${LYNX_TRELLO_APP_SECRET}"
    redirect_url: "https://lynx.example.com/api/v1/oauth/trello/callback"
    webhook_url: "https://lynx.example.com/api/v1/oauth/trello/webhook"`,
		setupNote: "Requires an HTTPS reverse proxy for the OAuth callback and webhook. Trello sends HTTP HEAD to webhook_url when registering hooks and expects 200. The sealed token is used to register webhooks and refresh the Trello identity; it is never shown.",
	},
	{
		key: "gitea", name: "Gitea", category: appCategoryDeveloper,
		description: "Issue and pull request events from Gitea repositories.",
		setup: `  gitea:
    enabled: true
    endpoint: "http://gitea:3000"
    token: "${LYNX_GITEA_TOKEN}"
    repos: ["owner/repo"]
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "drone", name: "Drone", category: appCategoryDeveloper,
		description: "Build lifecycle events from Drone CI.",
		setup: `  drone:
    enabled: true
    endpoint: "http://drone:80"
    token: "${LYNX_DRONE_TOKEN}"
    repos: ["owner/repo"]
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "wakapi", name: "Wakapi", category: appCategoryDeveloper,
		description: "Daily coding-time summaries from Wakapi.",
		setup: `  wakapi:
    enabled: true
    endpoint: "http://wakapi:3000"
    api_key: "${LYNX_WAKAPI_API_KEY}"
    interval: "1h"
    backfill: ""`,
	},
	{
		key: "uptimekuma", name: "Uptime Kuma", category: appCategoryMonitoring,
		description: "Monitor down, recovery, and maintenance transitions from Uptime Kuma.",
		setup: `  uptimekuma:
    enabled: true
    endpoint: "http://uptimekuma:3001"
    token: "${LYNX_UPTIMEKUMA_TOKEN}"
    interval: "1m"
    backfill: ""`,
		setupNote: "Polls GET /metrics with the metrics API key as Basic Auth (empty username, key as password).",
	},
	{
		key: "grafana", name: "Grafana", category: appCategoryMonitoring,
		description: "Firing and resolved alerts from Grafana Alertmanager.",
		setup: `  grafana:
    enabled: true
    endpoint: "http://grafana:3000"
    token: "${LYNX_GRAFANA_TOKEN}"
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "prometheus", name: "Prometheus", category: appCategoryMonitoring,
		description: "Firing and resolved alerts from Prometheus.",
		setup: `  prometheus:
    enabled: true
    endpoint: "http://prometheus:9090"
    username: ""
    password: ""
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "netalertx", name: "NetAlertX", category: appCategoryMonitoring,
		description: "Device presence changes from NetAlertX.",
		setup: `  netalertx:
    enabled: true
    endpoint: "http://netalertx:20212"
    token: "${LYNX_NETALERTX_TOKEN}"
    interval: "1m"
    backfill: ""`,
		setupNote: "The endpoint is the NetAlertX API server (GRAPHQL_PORT), not the web UI.",
	},
	{
		key: "komga", name: "Komga", category: appCategoryMedia,
		description: "New books and series from Komga.",
		setup: `  komga:
    enabled: true
    endpoint: "http://komga:25600"
    api_key: "${LYNX_KOMGA_API_KEY}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "metube", name: "MeTube", category: appCategoryMedia,
		description: "Finished and failed downloads from MeTube.",
		setup: `  metube:
    enabled: true
    endpoint: "http://metube:8081"
    username: ""
    password: ""
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "navidrome", name: "Navidrome", category: appCategoryMedia,
		description: "New albums from Navidrome.",
		setup: `  navidrome:
    enabled: true
    endpoint: "http://navidrome:4533"
    username: ""
    api_key: "${LYNX_NAVIDROME_API_KEY}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "transmission", name: "Transmission", category: appCategoryMedia,
		description: "Torrent added, completed, and removed events from Transmission.",
		setup: `  transmission:
    enabled: true
    endpoint: "http://nas:9091"
    username: ""
    password: "${LYNX_TRANSMISSION_PASSWORD}"
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "miniflux", name: "Miniflux", category: appCategoryReading,
		description: "New feed entries from Miniflux.",
		setup: `  miniflux:
    enabled: true
    endpoint: "http://miniflux:8080"
    api_key: "${LYNX_MINIFLUX_API_KEY}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "memos", name: "Memos", category: appCategoryReading,
		description: "New memos from Memos.",
		setup: `  memos:
    enabled: true
    endpoint: "http://memos:5230"
    token: "${LYNX_MEMOS_TOKEN}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "shiori", name: "Shiori", category: appCategoryReading,
		description: "New bookmarks from Shiori.",
		setup: `  shiori:
    enabled: true
    endpoint: "http://shiori:8080"
    username: "admin"
    password: "${LYNX_SHIORI_PASSWORD}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "karakeep", name: "Karakeep", category: appCategoryReading,
		description: "New bookmarks from Karakeep.",
		setup: `  karakeep:
    enabled: true
    endpoint: "http://karakeep:3000"
    api_key: "${LYNX_KARAKEEP_API_KEY}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "trilium", name: "Trilium", category: appCategoryReading,
		description: "New notes from Trilium.",
		setup: `  trilium:
    enabled: true
    endpoint: "http://trilium:8080"
    token: "${LYNX_TRILIUM_TOKEN}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "kanboard", name: "Kanboard", category: appCategoryAutomation,
		description: "Task creation and closure from Kanboard.",
		setup: `  kanboard:
    enabled: true
    endpoint: "http://kanboard"
    token: "${LYNX_KANBOARD_TOKEN}"
    project_id: 1
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "n8n", name: "n8n", category: appCategoryAutomation,
		description: "Workflow execution outcomes from n8n.",
		setup: `  n8n:
    enabled: true
    endpoint: "http://n8n:5678"
    api_key: "${LYNX_N8N_API_KEY}"
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "flowbot", name: "Flowbot", category: appCategoryAutomation,
		description: "Pipeline and workflow run outcomes from Flowbot.",
		setup: `  flowbot:
    enabled: true
    endpoint: "http://flowbot:6060"
    token: "${LYNX_FLOWBOT_TOKEN}"
    interval: "1m"
    backfill: ""`,
	},
	{
		key: "nocodb", name: "NocoDB", category: appCategoryAutomation,
		description: "New records from a NocoDB table.",
		setup: `  nocodb:
    enabled: true
    endpoint: "http://nocodb:8080"
    token: "${LYNX_NOCODB_TOKEN}"
    table_id: ""
    view_id: ""
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "fireflyiii", name: "Firefly III", category: appCategoryFinance,
		description: "New transactions from Firefly III.",
		setup: `  fireflyiii:
    enabled: true
    endpoint: "http://fireflyiii:8080"
    token: "${LYNX_FIREFLYIII_TOKEN}"
    interval: "5m"
    backfill: ""`,
	},
	{
		key: "duplicati", name: "Duplicati", category: appCategoryFinance,
		description: "Backup completion and failure from Duplicati.",
		setup: `  duplicati:
    enabled: true
    endpoint: "http://duplicati:8200"
    password: "${LYNX_DUPLICATI_PASSWORD}"
    interval: "1m"
    backfill: ""`,
	},
}

// connectorEnabledByKey maps each connectors config key to its
// enabled flag, read off the config struct so this page cannot drift
// from the assembled connectors.
func connectorEnabledByKey(cfg config.Config) map[string]bool {
	v := reflect.ValueOf(cfg.Connectors)
	t := v.Type()
	out := make(map[string]bool, t.NumField())
	for i := range t.NumField() {
		key := t.Field(i).Tag.Get("yaml")
		if key == "" {
			continue
		}
		enabled := v.Field(i).FieldByName("Enabled")
		if enabled.IsValid() && enabled.Kind() == reflect.Bool {
			out[key] = enabled.Bool()
		}
	}
	return out
}

// buildAppCards assembles the Connected and Available card sets of the
// Apps page from config, persisted connector states, ingest
// heartbeats, and the GitHub, Slack, and Trello connections. Exporters appear after their
// source has reported an event or process heartbeat; Connected requires
// a fresh last_alive_at. A heartbeat source that names a catalog app
// belongs to that app's card, never to a second exporter card.
func buildAppCards(cfg config.Config, states []connector.State, heartbeats []store.IngestHeartbeatInfo, github views.GitHubConnectionData, slack views.SlackConnectionData, trello views.TrelloConnectionData, now time.Time) (connected, available []views.AppCard, count int) {
	enabled := connectorEnabledByKey(cfg)
	stateByName := make(map[string]connector.State, len(states))
	for _, s := range states {
		stateByName[s.Name] = s
	}
	catalogKeys := make(map[string]bool, len(appCatalog))
	var cards []views.AppCard
	for _, entry := range appCatalog {
		catalogKeys[entry.key] = true
		if entry.key == "github" {
			cards = append(cards, githubAppCard(entry, github))
			continue
		}
		if entry.key == "slack" {
			cards = append(cards, slackAppCard(entry, slack))
			continue
		}
		if entry.key == "trello" {
			cards = append(cards, trelloAppCard(entry, trello))
			continue
		}
		cards = append(cards, connectorAppCard(entry, enabled[entry.key], stateByName[entry.key]))
	}
	for _, hb := range heartbeats {
		source := strings.TrimSpace(hb.Source)
		if source == "" || catalogKeys[source] {
			continue
		}
		cards = append(cards, exporterAppCard(hb, now))
	}
	sort.Slice(cards, func(i, j int) bool {
		return strings.ToLower(cards[i].Name) < strings.ToLower(cards[j].Name)
	})
	for _, card := range cards {
		if card.Connected {
			connected = append(connected, card)
			count++
		} else {
			available = append(available, card)
		}
	}
	return connected, available, count
}

func baseAppCard(entry appCatalogEntry) views.AppCard {
	return views.AppCard{
		Key:         entry.key,
		Name:        entry.name,
		Description: entry.description,
		Category:    entry.category,
		Source:      entry.key,
		Setup:       entry.setup,
		SetupNote:   entry.setupNote,
	}
}

func connectorAppCard(entry appCatalogEntry, enabled bool, state connector.State) views.AppCard {
	card := baseAppCard(entry)
	card.Kind = "connector"
	card.EventsURL = views.EventsURL(views.EventFilter{Source: entry.key}, 1)
	if !enabled {
		card.StatusLabel = "Not configured"
		card.StatusClass = "app-status is-muted"
		return card
	}
	card.Connected = true
	switch {
	case state.LastError != "":
		card.StatusLabel = "Error"
		card.StatusClass = "app-status is-error"
		card.Error = state.LastError
		card.DetailLabel = "Last poll"
		card.DetailAt = state.LastPollAt
		if card.DetailAt.IsZero() {
			card.DetailAt = state.UpdatedAt
		}
	case !state.LastSuccessAt.IsZero():
		card.StatusLabel = "Connected"
		card.StatusClass = "app-status is-connected"
		card.DetailLabel = "Last success"
		card.DetailAt = state.LastSuccessAt
	default:
		card.StatusLabel = "Starting"
		card.StatusClass = "app-status is-starting"
		card.Detail = "No successful poll yet."
	}
	return card
}

func githubAppCard(entry appCatalogEntry, github views.GitHubConnectionData) views.AppCard {
	card := baseAppCard(entry)
	card.Kind = "github"
	card.GitHub = github
	card.EventsURL = views.EventsURL(views.EventFilter{Source: "github"}, 1)
	switch {
	case !github.Enabled:
		card.StatusLabel = "Disabled"
		card.StatusClass = "app-status is-muted"
	case !github.Linked:
		card.StatusLabel = "Not connected"
		card.StatusClass = "app-status is-starting"
		card.Setup = ""
		card.SetupNote = ""
	default:
		card.Connected = true
		card.StatusLabel = "Connected"
		card.StatusClass = "app-status is-connected"
		card.Setup = ""
		card.SetupNote = ""
	}
	return card
}

func slackAppCard(entry appCatalogEntry, slack views.SlackConnectionData) views.AppCard {
	card := baseAppCard(entry)
	card.Kind = "slack"
	card.Slack = slack
	card.EventsURL = views.EventsURL(views.EventFilter{Source: "slack"}, 1)
	switch {
	case !slack.Enabled:
		card.StatusLabel = "Disabled"
		card.StatusClass = "app-status is-muted"
	case !slack.Linked:
		card.StatusLabel = "Not connected"
		card.StatusClass = "app-status is-starting"
		card.Setup = ""
		card.SetupNote = ""
	default:
		card.Connected = true
		card.StatusLabel = "Connected"
		card.StatusClass = "app-status is-connected"
		card.Setup = ""
		card.SetupNote = ""
	}
	return card
}

func trelloAppCard(entry appCatalogEntry, trello views.TrelloConnectionData) views.AppCard {
	card := baseAppCard(entry)
	card.Kind = "trello"
	card.Trello = trello
	card.EventsURL = views.EventsURL(views.EventFilter{Source: "trello"}, 1)
	switch {
	case !trello.Enabled:
		card.StatusLabel = "Disabled"
		card.StatusClass = "app-status is-muted"
	case !trello.Linked:
		card.StatusLabel = "Not connected"
		card.StatusClass = "app-status is-starting"
		card.Setup = ""
		card.SetupNote = ""
	default:
		card.Connected = true
		card.StatusLabel = "Connected"
		card.StatusClass = "app-status is-connected"
		card.Setup = ""
		card.SetupNote = ""
	}
	return card
}

func exporterAppCard(hb store.IngestHeartbeatInfo, now time.Time) views.AppCard {
	name := hb.Source
	description := "Events reported through the ingest API."
	switch hb.Source {
	case "docker":
		name = "Docker exporter"
		description = "Container events from the Docker exporter CLI."
	case "systemd":
		name = "systemd exporter"
		description = "Unit status from the systemd exporter CLI."
	case "nut":
		name = "NUT exporter"
		description = "UPS status from the NUT (upsc) exporter CLI."
	case "smart":
		name = "SMART exporter"
		description = "Disk health from the SMART exporter CLI."
	}
	card := views.AppCard{
		Key:         hb.Source,
		Name:        name,
		Description: description,
		Category:    appCategoryAPI,
		Source:      hb.Source,
		Kind:        "exporter",
		EventsURL:   views.EventsURL(views.EventFilter{Source: hb.Source}, 1),
	}
	alive := !hb.LastAliveAt.IsZero() && !now.Before(hb.LastAliveAt) && now.Sub(hb.LastAliveAt) <= exporterAliveFresh
	if alive {
		card.Connected = true
		card.StatusLabel = "Connected"
		card.StatusClass = "app-status is-connected"
		card.DetailLabel = "Last alive"
		card.DetailAt = hb.LastAliveAt
		return card
	}
	card.StatusLabel = "Offline"
	card.StatusClass = "app-status is-muted"
	switch {
	case !hb.LastAliveAt.IsZero():
		card.DetailLabel = "Last alive"
		card.DetailAt = hb.LastAliveAt
	case !hb.LastSeenAt.IsZero():
		card.DetailLabel = "Last seen"
		card.DetailAt = hb.LastSeenAt
	default:
		card.Detail = "No process heartbeat yet."
	}
	return card
}

func (a *App) handleAppsPage(c fiber.Ctx) error {
	states, err := a.store.ListConnectorStates(c.Context())
	if err != nil {
		return err
	}
	heartbeats, err := a.store.ListIngestHeartbeats(c.Context())
	if err != nil {
		return err
	}
	tokens, err := a.store.ListAPITokens(c.Context())
	if err != nil {
		return err
	}
	github, err := a.githubOAuth.ConnectionData(c.Context())
	if err != nil {
		return err
	}
	slackConn, err := a.slackOAuth.ConnectionData(c.Context())
	if err != nil {
		return err
	}
	trelloConn, err := a.trelloOAuth.ConnectionData(c.Context())
	if err != nil {
		return err
	}
	connected, available, count := buildAppCards(a.cfg, states, heartbeats, github, slackConn, trelloConn, time.Now().UTC())
	return a.render(c, views.AppsPage(views.AppsPageData{
		CSRFToken:      csrfFromLocals(c),
		ConnectedCount: count,
		TokenCount:     len(tokens),
		Categories:     appCategories,
		Connected:      connected,
		Available:      available,
	}))
}

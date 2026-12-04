package config

import (
	"strings"
	"time"
)

// ConnectorsConfig holds every built-in connector's settings.
type ConnectorsConfig struct {
	GitHub       GitHubConfig       `json:"github" yaml:"github" mapstructure:"github"`
	Slack        SlackConfig        `json:"slack" yaml:"slack" mapstructure:"slack"`
	Trello       TrelloConfig       `json:"trello" yaml:"trello" mapstructure:"trello"`
	Miniflux     MinifluxConfig     `json:"miniflux" yaml:"miniflux" mapstructure:"miniflux"`
	Transmission TransmissionConfig `json:"transmission" yaml:"transmission" mapstructure:"transmission"`
	Memos        MemosConfig        `json:"memos" yaml:"memos" mapstructure:"memos"`
	Gitea        GiteaConfig        `json:"gitea" yaml:"gitea" mapstructure:"gitea"`
	Shiori       ShioriConfig       `json:"shiori" yaml:"shiori" mapstructure:"shiori"`
	Karakeep     KarakeepConfig     `json:"karakeep" yaml:"karakeep" mapstructure:"karakeep"`
	Kanboard     KanboardConfig     `json:"kanboard" yaml:"kanboard" mapstructure:"kanboard"`
	FireflyIII   FireflyIIIConfig   `json:"fireflyiii" yaml:"fireflyiii" mapstructure:"fireflyiii"`
	Drone        DroneConfig        `json:"drone" yaml:"drone" mapstructure:"drone"`
	Trilium      TriliumConfig      `json:"trilium" yaml:"trilium" mapstructure:"trilium"`
	NocoDB       NocoDBConfig       `json:"nocodb" yaml:"nocodb" mapstructure:"nocodb"`
	UptimeKuma   UptimeKumaConfig   `json:"uptimekuma" yaml:"uptimekuma" mapstructure:"uptimekuma"`
	NetAlertX    NetAlertXConfig    `json:"netalertx" yaml:"netalertx" mapstructure:"netalertx"`
	Wakapi       WakapiConfig       `json:"wakapi" yaml:"wakapi" mapstructure:"wakapi"`
	Komga        KomgaConfig        `json:"komga" yaml:"komga" mapstructure:"komga"`
	MeTube       MeTubeConfig       `json:"metube" yaml:"metube" mapstructure:"metube"`
	Navidrome    NavidromeConfig    `json:"navidrome" yaml:"navidrome" mapstructure:"navidrome"`
	Duplicati    DuplicatiConfig    `json:"duplicati" yaml:"duplicati" mapstructure:"duplicati"`
	N8n          N8nConfig          `json:"n8n" yaml:"n8n" mapstructure:"n8n"`
	Grafana      GrafanaConfig      `json:"grafana" yaml:"grafana" mapstructure:"grafana"`
	Prometheus   PrometheusConfig   `json:"prometheus" yaml:"prometheus" mapstructure:"prometheus"`
	Flowbot      FlowbotConfig      `json:"flowbot" yaml:"flowbot" mapstructure:"flowbot"`
}

// ConnectorConfig holds the fields every polling connector shares.
type ConnectorConfig struct {
	Enabled  bool   `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	Endpoint string `json:"endpoint" yaml:"endpoint" mapstructure:"endpoint"`
	Interval string `json:"interval" yaml:"interval" mapstructure:"interval"`
	Backfill string `json:"backfill" yaml:"backfill" mapstructure:"backfill"`
}

// MinConnectorInterval is the smallest polling interval a connector may use.
const MinConnectorInterval = 30 * time.Second

// IntervalDuration parses Interval, falling back to def and clamping to
// MinConnectorInterval so a typo cannot hammer a vendor API.
func (c ConnectorConfig) IntervalDuration(def time.Duration) time.Duration {
	d, err := time.ParseDuration(c.Interval)
	if err != nil || d <= 0 {
		d = def
	}
	if d < MinConnectorInterval {
		return MinConnectorInterval
	}
	return d
}

// BackfillDuration parses Backfill; empty or invalid means no backfill.
func (c ConnectorConfig) BackfillDuration() time.Duration {
	d, err := time.ParseDuration(c.Backfill)
	if err != nil || d < 0 {
		return 0
	}
	return d
}

// GitHubConfig holds OAuth app settings (M3). GitHub is the webhook
// exception among connectors: it does not poll.
type GitHubConfig struct {
	Enabled       bool   `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	ClientID      string `json:"client_id" yaml:"client_id" mapstructure:"client_id"`
	ClientSecret  string `json:"client_secret" yaml:"client_secret" mapstructure:"client_secret"`
	WebhookSecret string `json:"webhook_secret" yaml:"webhook_secret" mapstructure:"webhook_secret"`
	RedirectURL   string `json:"redirect_url" yaml:"redirect_url" mapstructure:"redirect_url"`
}

// SlackConfig holds Slack app OAuth and Events API settings.
// Slack is a webhook exception among connectors: it does not poll.
type SlackConfig struct {
	Enabled       bool   `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	ClientID      string `json:"client_id" yaml:"client_id" mapstructure:"client_id"`
	ClientSecret  string `json:"client_secret" yaml:"client_secret" mapstructure:"client_secret"`
	SigningSecret string `json:"signing_secret" yaml:"signing_secret" mapstructure:"signing_secret"`
	RedirectURL   string `json:"redirect_url" yaml:"redirect_url" mapstructure:"redirect_url"`
	// Scopes are bot token scopes for a typical Events API install.
	// When empty, SlackDefaultBotScopes is used.
	Scopes []string `json:"scopes" yaml:"scopes" mapstructure:"scopes"`
}

// SlackDefaultBotScopes is the bot-token scope set Lynx requests when
// connectors.slack.scopes is empty. These cover mentions, messages in
// conversations the bot is in, reactions, and channel membership facts.
var SlackDefaultBotScopes = []string{
	"app_mentions:read",
	"channels:history",
	"channels:read",
	"groups:history",
	"groups:read",
	"im:history",
	"im:read",
	"mpim:history",
	"mpim:read",
	"reactions:read",
	"team:read",
}

// BotScopes returns configured scopes, or SlackDefaultBotScopes when
// none are set. Empty strings in the configured list are ignored.
func (c SlackConfig) BotScopes() []string {
	out := make([]string, 0, len(c.Scopes))
	for _, s := range c.Scopes {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return append([]string(nil), SlackDefaultBotScopes...)
	}
	return out
}

// TrelloConfig holds Trello OAuth 1.0a and webhook settings.
// Trello is a webhook exception among connectors: it does not poll.
type TrelloConfig struct {
	Enabled     bool   `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	APIKey      string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
	AppSecret   string `json:"app_secret" yaml:"app_secret" mapstructure:"app_secret"`
	RedirectURL string `json:"redirect_url" yaml:"redirect_url" mapstructure:"redirect_url"`
	WebhookURL  string `json:"webhook_url" yaml:"webhook_url" mapstructure:"webhook_url"`
	// Expiration is the Trello token lifetime requested at authorize
	// time: 1hour, 1day, 30days, or never. Empty uses never.
	Expiration string `json:"expiration" yaml:"expiration" mapstructure:"expiration"`
	// BoardIDs, when set, limits webhook registration to those boards.
	// Empty means every open board the authorized member can access.
	BoardIDs []string `json:"board_ids" yaml:"board_ids" mapstructure:"board_ids"`
}

// TokenExpiration returns a Trello authorize expiration value.
func (c TrelloConfig) TokenExpiration() string {
	switch strings.ToLower(strings.TrimSpace(c.Expiration)) {
	case "1hour", "1day", "30days", "never":
		return strings.ToLower(strings.TrimSpace(c.Expiration))
	default:
		return "never"
	}
}

// MinifluxConfig holds Miniflux connector settings.
type MinifluxConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	APIKey          string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
}

// TransmissionConfig holds Transmission RPC connector settings.
type TransmissionConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Username        string `json:"username" yaml:"username" mapstructure:"username"`
	Password        string `json:"password" yaml:"password" mapstructure:"password"`
}

// MemosConfig holds Memos connector settings.
type MemosConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

// GiteaConfig holds Gitea connector settings. Repos scopes polling
// to repositories in owner/name form.
type GiteaConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string   `json:"token" yaml:"token" mapstructure:"token"`
	Repos           []string `json:"repos" yaml:"repos" mapstructure:"repos"`
}

// ShioriConfig holds Shiori connector settings.
type ShioriConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Username        string `json:"username" yaml:"username" mapstructure:"username"`
	Password        string `json:"password" yaml:"password" mapstructure:"password"`
}

// KarakeepConfig holds Karakeep connector settings.
type KarakeepConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	APIKey          string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
}

// KanboardConfig holds Kanboard connector settings. ProjectID scopes
// polling to one project.
type KanboardConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
	ProjectID       int    `json:"project_id" yaml:"project_id" mapstructure:"project_id"`
}

// FireflyIIIConfig holds Firefly III connector settings.
type FireflyIIIConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

// DroneConfig holds Drone connector settings. Repos scopes polling
// to repositories in owner/name form.
type DroneConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string   `json:"token" yaml:"token" mapstructure:"token"`
	Repos           []string `json:"repos" yaml:"repos" mapstructure:"repos"`
}

// TriliumConfig holds Trilium connector settings.
type TriliumConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

// NocoDBConfig holds NocoDB connector settings. TableID scopes
// polling to one table; ViewID optionally scopes it to one view.
type NocoDBConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
	TableID         string `json:"table_id" yaml:"table_id" mapstructure:"table_id"`
	ViewID          string `json:"view_id" yaml:"view_id" mapstructure:"view_id"`
}

// UptimeKumaConfig holds Uptime Kuma connector settings. Token is
// the metrics API key (Basic Auth password with an empty username).
type UptimeKumaConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

// NetAlertXConfig holds NetAlertX connector settings.
type NetAlertXConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

// WakapiConfig holds Wakapi connector settings.
type WakapiConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	APIKey          string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
}

// KomgaConfig holds Komga connector settings.
type KomgaConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	APIKey          string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
}

// MeTubeConfig holds MeTube connector settings. Username and
// Password are optional HTTP basic auth, used when MeTube sits
// behind a reverse proxy that requires it.
type MeTubeConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Username        string `json:"username" yaml:"username" mapstructure:"username"`
	Password        string `json:"password" yaml:"password" mapstructure:"password"`
}

// NavidromeConfig holds Navidrome connector settings. APIKey is
// the OpenSubsonic API key used with Username.
type NavidromeConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Username        string `json:"username" yaml:"username" mapstructure:"username"`
	APIKey          string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
}

// DuplicatiConfig holds Duplicati connector settings. Password is
// the server access password used to obtain a short-lived AccessToken.
type DuplicatiConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Password        string `json:"password" yaml:"password" mapstructure:"password"`
}

// N8nConfig holds n8n connector settings.
type N8nConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	APIKey          string `json:"api_key" yaml:"api_key" mapstructure:"api_key"`
}

// GrafanaConfig holds Grafana connector settings. Token is a
// service-account token used as a Bearer credential.
type GrafanaConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

// PrometheusConfig holds Prometheus connector settings. Username
// and Password are optional HTTP basic auth.
type PrometheusConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Username        string `json:"username" yaml:"username" mapstructure:"username"`
	Password        string `json:"password" yaml:"password" mapstructure:"password"`
}

// FlowbotConfig holds Flowbot connector settings. Token is sent as
// Authorization Bearer and X-AccessToken.
type FlowbotConfig struct {
	ConnectorConfig `mapstructure:",squash"`
	Token           string `json:"token" yaml:"token" mapstructure:"token"`
}

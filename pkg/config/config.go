// Package config loads lynx.yaml runtime configuration via Viper.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config is the root runtime configuration.
type Config struct {
	Listen         string           `json:"listen" yaml:"listen" mapstructure:"listen"`
	TrustedProxies []string         `json:"trusted_proxies" yaml:"trusted_proxies" mapstructure:"trusted_proxies"`
	AllowedHosts   []string         `json:"allowed_hosts" yaml:"allowed_hosts" mapstructure:"allowed_hosts"`
	Postgres       PostgresConfig   `json:"postgres" yaml:"postgres" mapstructure:"postgres"`
	Redis          RedisConfig      `json:"redis" yaml:"redis" mapstructure:"redis"`
	Security       SecurityConfig   `json:"security" yaml:"security" mapstructure:"security"`
	Retention      RetentionConfig  `json:"retention" yaml:"retention" mapstructure:"retention"`
	Ingest         IngestConfig     `json:"ingest" yaml:"ingest" mapstructure:"ingest"`
	Panel          PanelConfig      `json:"panel" yaml:"panel" mapstructure:"panel"`
	Action         ActionConfig     `json:"action" yaml:"action" mapstructure:"action"`
	Connectors     ConnectorsConfig `json:"connectors" yaml:"connectors" mapstructure:"connectors"`
	MCP            MCPConfig        `json:"mcp" yaml:"mcp" mapstructure:"mcp"`
	Metrics        MetricsConfig    `json:"metrics" yaml:"metrics" mapstructure:"metrics"`
	Pipelines      PipelinesConfig  `json:"pipelines" yaml:"pipelines" mapstructure:"pipelines"`
	Log            LogConfig        `json:"log" yaml:"log" mapstructure:"log"`
	Pprof          PprofConfig      `json:"pprof" yaml:"pprof" mapstructure:"pprof"`
}

// PostgresConfig holds database DSN and pool settings.
type PostgresConfig struct {
	DSN             string `json:"dsn" yaml:"dsn" mapstructure:"dsn"`
	MaxOpenConns    int    `json:"max_open_conns" yaml:"max_open_conns" mapstructure:"max_open_conns"`
	MaxIdleConns    int    `json:"max_idle_conns" yaml:"max_idle_conns" mapstructure:"max_idle_conns"`
	ConnMaxLifetime string `json:"conn_max_lifetime" yaml:"conn_max_lifetime" mapstructure:"conn_max_lifetime"`
}

// ConnMaxLifetimeDuration is the maximum age of a pooled connection.
// An empty or invalid value uses 30 minutes.
func (c PostgresConfig) ConnMaxLifetimeDuration() time.Duration {
	if c.ConnMaxLifetime == "" {
		return 30 * time.Minute
	}
	d, err := time.ParseDuration(c.ConnMaxLifetime)
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Addr     string `json:"addr" yaml:"addr" mapstructure:"addr"`
	Password string `json:"password" yaml:"password" mapstructure:"password"`
	DB       int    `json:"db" yaml:"db" mapstructure:"db"`
}

// SecurityConfig holds auth and crypto settings.
type SecurityConfig struct {
	MasterKeyEnv string `json:"master_key_env" yaml:"master_key_env" mapstructure:"master_key_env"`
}

// RetentionConfig holds Event TTL, RawEvent TTL, pipeline-run TTL,
// Redis stream caps, and batched cleanup settings.
type RetentionConfig struct {
	EventDays         int    `json:"event_days" yaml:"event_days" mapstructure:"event_days"`
	RawEventDays      int    `json:"raw_event_days" yaml:"raw_event_days" mapstructure:"raw_event_days"`
	PipelineRunDays   int    `json:"pipeline_run_days" yaml:"pipeline_run_days" mapstructure:"pipeline_run_days"`
	StreamMaxLen      int    `json:"stream_maxlen" yaml:"stream_maxlen" mapstructure:"stream_maxlen"`
	PipelineDLQMaxLen int    `json:"pipeline_dlq_maxlen" yaml:"pipeline_dlq_maxlen" mapstructure:"pipeline_dlq_maxlen"`
	PipelineDLQTTL    string `json:"pipeline_dlq_ttl" yaml:"pipeline_dlq_ttl" mapstructure:"pipeline_dlq_ttl"`
	AuditDays         int    `json:"audit_days" yaml:"audit_days" mapstructure:"audit_days"`
	OutboxDays        int    `json:"outbox_days" yaml:"outbox_days" mapstructure:"outbox_days"`
	CleanupBatch      int    `json:"cleanup_batch" yaml:"cleanup_batch" mapstructure:"cleanup_batch"`
	CleanupSleep      string `json:"cleanup_sleep" yaml:"cleanup_sleep" mapstructure:"cleanup_sleep"`
}

// CleanupSleepDuration is the pause between retention delete batches.
func (c RetentionConfig) CleanupSleepDuration() time.Duration {
	if c.CleanupSleep == "" {
		return 50 * time.Millisecond
	}
	d, err := time.ParseDuration(c.CleanupSleep)
	if err != nil || d < 0 {
		return 50 * time.Millisecond
	}
	return d
}

// PipelineDLQTTLDuration parses the DLQ age cap. An empty value uses
// the 168h default; "0" disables age trimming.
func (c RetentionConfig) PipelineDLQTTLDuration() time.Duration {
	if c.PipelineDLQTTL == "" {
		return 168 * time.Hour
	}
	if c.PipelineDLQTTL == "0" {
		return 0
	}
	d, err := time.ParseDuration(c.PipelineDLQTTL)
	if err != nil || d < 0 {
		return 168 * time.Hour
	}
	return d
}

// IngestConfig holds ingest limits.
type IngestConfig struct {
	MaxBodyBytes   int64           `json:"max_body_bytes" yaml:"max_body_bytes" mapstructure:"max_body_bytes"`
	MaxBatch       int             `json:"max_batch" yaml:"max_batch" mapstructure:"max_batch"`
	RatePerMinute  float64         `json:"rate_per_minute" yaml:"rate_per_minute" mapstructure:"rate_per_minute"`
	MaxPayloadJSON int             `json:"max_payload_json" yaml:"max_payload_json" mapstructure:"max_payload_json"`
	Hooks          HooksConfig     `json:"hooks" yaml:"hooks" mapstructure:"hooks"`
	IdempotencyTTL string          `json:"idempotency_ttl" yaml:"idempotency_ttl" mapstructure:"idempotency_ttl"`
	Redaction      RedactionConfig `json:"redaction" yaml:"redaction" mapstructure:"redaction"`
}

// IdempotencyTTLDuration is the replay window for Idempotency-Key.
// An empty value uses 15m; "0" disables header-based replay (source
// plus external_id uniqueness still applies).
func (c IngestConfig) IdempotencyTTLDuration() time.Duration {
	if c.IdempotencyTTL == "" {
		return 15 * time.Minute
	}
	if c.IdempotencyTTL == "0" {
		return 0
	}
	d, err := time.ParseDuration(c.IdempotencyTTL)
	if err != nil || d < 0 {
		return 15 * time.Minute
	}
	return d
}

// RedactionConfig masks secret-looking payload keys before persist.
type RedactionConfig struct {
	Enabled  *bool    `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	Keys     []string `json:"keys" yaml:"keys" mapstructure:"keys"`
	Patterns []string `json:"patterns" yaml:"patterns" mapstructure:"patterns"`
}

// EnabledOrDefault reports whether ingest redaction is on (default true).
func (c RedactionConfig) EnabledOrDefault() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// PipelinesConfig holds global pipeline execution defaults.
type PipelinesConfig struct {
	Retry           PipelineRetryConfig `json:"retry" yaml:"retry" mapstructure:"retry"`
	Workers         int                 `json:"workers" yaml:"workers" mapstructure:"workers"`
	RunTimeout      string              `json:"run_timeout" yaml:"run_timeout" mapstructure:"run_timeout"`
	MaxDeliveries   int                 `json:"max_deliveries" yaml:"max_deliveries" mapstructure:"max_deliveries"`
	ClaimIdle       string              `json:"claim_idle" yaml:"claim_idle" mapstructure:"claim_idle"`
	ShutdownTimeout string              `json:"shutdown_timeout" yaml:"shutdown_timeout" mapstructure:"shutdown_timeout"`
}

// RunTimeoutDuration is the total budget for one pipeline run (project + execute).
func (c PipelinesConfig) RunTimeoutDuration() time.Duration {
	if c.RunTimeout == "" {
		return 30 * time.Second
	}
	d, err := time.ParseDuration(c.RunTimeout)
	if err != nil || d <= 0 {
		return 30 * time.Second
	}
	return d
}

// ClaimIdleDuration is how long a Redis PEL message may sit idle before reclaim.
func (c PipelinesConfig) ClaimIdleDuration() time.Duration {
	if c.ClaimIdle == "" {
		return 60 * time.Second
	}
	d, err := time.ParseDuration(c.ClaimIdle)
	if err != nil || d <= 0 {
		return 60 * time.Second
	}
	return d
}

// ShutdownTimeoutDuration is the fallback wait for in-flight work on SIGTERM.
func (c PipelinesConfig) ShutdownTimeoutDuration() time.Duration {
	if c.ShutdownTimeout == "" {
		return 20 * time.Second
	}
	d, err := time.ParseDuration(c.ShutdownTimeout)
	if err != nil || d <= 0 {
		return 20 * time.Second
	}
	return d
}

// PipelineRetryConfig is the default transient backoff for http_request
// and external notify steps.
type PipelineRetryConfig struct {
	Enabled  *bool  `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	Attempts int    `json:"attempts" yaml:"attempts" mapstructure:"attempts"`
	Interval string `json:"interval" yaml:"interval" mapstructure:"interval"`
}

// EnabledOrDefault reports whether step retry is on (default true).
func (c PipelineRetryConfig) EnabledOrDefault() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// IntervalDuration is the sleep between transient attempts (default 1s).
func (c PipelineRetryConfig) IntervalDuration() time.Duration {
	if c.Interval == "" {
		return time.Second
	}
	d, err := time.ParseDuration(c.Interval)
	if err != nil || d <= 0 {
		return time.Second
	}
	return d
}

// HooksConfig controls the generic inbound webhook receiver.
type HooksConfig struct {
	// Enabled defaults to true when nil. Set false to disable the
	// /api/v1/ingest/hooks endpoints.
	Enabled *bool `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	// HMACSecret is the shared signing key for senders that HMAC the
	// body (Gitea, Forgejo, some NAS tools). Empty disables HMAC auth.
	// Prefer ${VAR} expansion; the secret is never logged.
	HMACSecret string `json:"hmac_secret" yaml:"hmac_secret" mapstructure:"hmac_secret"`
}

// EnabledOrDefault reports whether inbound hooks are on (default true).
func (c HooksConfig) EnabledOrDefault() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// MetricsConfig controls the Prometheus text /metrics endpoint.
type MetricsConfig struct {
	// Enabled defaults to true when nil. Set false to unbind /metrics.
	Enabled *bool `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
	// Token, when set, requires Authorization: Bearer. An empty token
	// leaves /metrics unauthenticated on the process listen address,
	// the same exposure model as /healthz and /readyz.
	Token string `json:"token" yaml:"token" mapstructure:"token"`
}

// EnabledOrDefault reports whether /metrics is on (default true).
func (c MetricsConfig) EnabledOrDefault() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// PanelConfig holds UI list defaults.
type PanelConfig struct {
	DefaultDays int `json:"default_days" yaml:"default_days" mapstructure:"default_days"`
}

// ActionConfig holds http_request SSRF policy.
type ActionConfig struct {
	HTTPAllowCIDRs []string `json:"http_allow_cidrs" yaml:"http_allow_cidrs" mapstructure:"http_allow_cidrs"`
	HTTPAllowHosts []string `json:"http_allow_hosts" yaml:"http_allow_hosts" mapstructure:"http_allow_hosts"`
	HTTPTimeout    string   `json:"http_timeout" yaml:"http_timeout" mapstructure:"http_timeout"`
	HTTPMaxBody    int64    `json:"http_max_body" yaml:"http_max_body" mapstructure:"http_max_body"`
}

// HTTPMaxBodyOrDefault is the cap on inbound HTTP response bodies.
func (c ActionConfig) HTTPMaxBodyOrDefault() int64 {
	if c.HTTPMaxBody <= 0 {
		return 2 << 20
	}
	return c.HTTPMaxBody
}

// PprofConfig controls the optional net/http/pprof endpoint.
// Listen empty (the default) leaves pprof disabled. Bind to a
// loopback address such as "127.0.0.1:6060" when investigating leaks.
type PprofConfig struct {
	Listen string `json:"listen" yaml:"listen" mapstructure:"listen"`
}

// ConnectorsConfig holds every built-in connector's settings.
type ConnectorsConfig struct {
	GitHub       GitHubConfig       `json:"github" yaml:"github" mapstructure:"github"`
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

// MCPConfig toggles the MCP surface.
type MCPConfig struct {
	Enabled bool `json:"enabled" yaml:"enabled" mapstructure:"enabled"`
}

// LogConfig holds structured logging settings consumed by pkg/flog.
type LogConfig struct {
	Level       string            `json:"level" yaml:"level" mapstructure:"level"`
	Caller      bool              `json:"caller" yaml:"caller" mapstructure:"caller"`
	StackTrace  bool              `json:"stack_trace" yaml:"stack_trace" mapstructure:"stack_trace"`
	JSONOutput  bool              `json:"json_output" yaml:"json_output" mapstructure:"json_output"`
	FileLog     bool              `json:"file_log" yaml:"file_log" mapstructure:"file_log"`
	FileLogPath string            `json:"file_log_path" yaml:"file_log_path" mapstructure:"file_log_path"`
	ModuleLevel map[string]string `json:"module_level" yaml:"module_level" mapstructure:"module_level"`
	Sampling    *LogSampling      `json:"sampling" yaml:"sampling" mapstructure:"sampling"`
	Rotation    *LogRotation      `json:"rotation" yaml:"rotation" mapstructure:"rotation"`
}

// LogSampling configures burst sampling for high-frequency log points.
type LogSampling struct {
	Burst  int `json:"burst" yaml:"burst" mapstructure:"burst"`
	Period int `json:"period" yaml:"period" mapstructure:"period"` // seconds
}

// LogRotation configures log file rotation using lumberjack.
type LogRotation struct {
	MaxSize    int  `json:"max_size" yaml:"max_size" mapstructure:"max_size"`
	MaxAge     int  `json:"max_age" yaml:"max_age" mapstructure:"max_age"`
	MaxBackups int  `json:"max_backups" yaml:"max_backups" mapstructure:"max_backups"`
	Compress   bool `json:"compress" yaml:"compress" mapstructure:"compress"`
}

// Default returns sane LAN defaults.
func Default() Config {
	return Config{
		Listen: "0.0.0.0:6123",
		Postgres: PostgresConfig{
			DSN:             "postgres://lynx:lynx@localhost:5432/lynx?sslmode=disable",
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: "30m",
		},
		Redis: RedisConfig{
			Addr: "localhost:6379",
		},
		Security: SecurityConfig{
			MasterKeyEnv: "LYNX_MASTER_KEY",
		},
		Retention: RetentionConfig{
			EventDays:         60,
			RawEventDays:      60,
			PipelineRunDays:   60,
			StreamMaxLen:      100000,
			PipelineDLQMaxLen: 1000,
			PipelineDLQTTL:    "168h",
			AuditDays:         90,
			OutboxDays:        7,
			CleanupBatch:      1000,
			CleanupSleep:      "50ms",
		},
		Ingest: IngestConfig{
			MaxBodyBytes:   1 << 20,
			MaxBatch:       500,
			RatePerMinute:  600,
			MaxPayloadJSON: 256 << 10,
			IdempotencyTTL: "15m",
		},
		Pipelines: PipelinesConfig{
			Retry: PipelineRetryConfig{
				Attempts: 3,
				Interval: "1s",
			},
			Workers:         2,
			RunTimeout:      "30s",
			MaxDeliveries:   5,
			ClaimIdle:       "60s",
			ShutdownTimeout: "20s",
		},
		Panel: PanelConfig{
			DefaultDays: 7,
		},
		Action: ActionConfig{
			HTTPTimeout: "10s",
			HTTPMaxBody: 2 << 20,
		},
		Log: LogConfig{
			Level: "info",
		},
	}
}

// Load reads path via Viper (with ${VAR} env expansion in the file) or
// returns Default if the file is missing.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg.normalize(), nil
	}
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		if os.IsNotExist(err) {
			return cfg.normalize(), nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := expandConfigFileEnv(v, path); err != nil {
		return cfg, fmt.Errorf("expand config env: %w", err)
	}
	if err := v.Unmarshal(&cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return cfg.normalize(), nil
}

// expandConfigFileEnv re-reads the config file with ${VAR} / $VAR substituted
// from the process environment so secrets need not be committed in plaintext.
func expandConfigFileEnv(v *viper.Viper, path string) error {
	raw, err := os.ReadFile(path) //nolint:gosec // path is operator-provided config
	if err != nil {
		return err
	}
	return v.ReadConfig(strings.NewReader(os.ExpandEnv(string(raw))))
}

func (c Config) normalize() Config {
	c.Retention = c.Retention.normalize(c.Retention.EventDays)
	c.Postgres = c.Postgres.normalize()
	c.Pipelines = c.Pipelines.normalize()
	if c.Action.HTTPMaxBody <= 0 {
		c.Action.HTTPMaxBody = 2 << 20
	}
	if c.Ingest.IdempotencyTTL == "" {
		c.Ingest.IdempotencyTTL = "15m"
	}
	if c.Panel.DefaultDays <= 0 {
		c.Panel.DefaultDays = 7
	}
	if c.Panel.DefaultDays > c.Retention.EventDays {
		c.Panel.DefaultDays = c.Retention.EventDays
	}
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}
	return c
}

func (c RetentionConfig) normalize(eventDays int) RetentionConfig {
	if eventDays <= 0 {
		eventDays = 60
	}
	c.EventDays = eventDays
	if c.RawEventDays <= 0 {
		c.RawEventDays = c.EventDays
	}
	if c.PipelineRunDays <= 0 {
		c.PipelineRunDays = c.EventDays
	}
	// 0 (omitted) uses the 100_000 default; a negative value disables trim.
	if c.StreamMaxLen == 0 {
		c.StreamMaxLen = 100000
	}
	if c.StreamMaxLen < 0 {
		c.StreamMaxLen = 0
	}
	if c.AuditDays <= 0 {
		c.AuditDays = 90
	}
	if c.OutboxDays <= 0 {
		c.OutboxDays = 7
	}
	if c.CleanupBatch <= 0 {
		c.CleanupBatch = 1000
	}
	if c.CleanupSleep == "" {
		c.CleanupSleep = "50ms"
	}
	return c
}

func (c PostgresConfig) normalize() PostgresConfig {
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = 25
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = 10
	}
	if c.ConnMaxLifetime == "" {
		c.ConnMaxLifetime = "30m"
	}
	return c
}

func (c PipelinesConfig) normalize() PipelinesConfig {
	if c.Workers <= 0 {
		c.Workers = 2
	}
	if c.Workers > 16 {
		c.Workers = 16
	}
	if c.MaxDeliveries <= 0 {
		c.MaxDeliveries = 5
	}
	if c.RunTimeout == "" {
		c.RunTimeout = "30s"
	}
	if c.ClaimIdle == "" {
		c.ClaimIdle = "60s"
	}
	if c.ShutdownTimeout == "" {
		c.ShutdownTimeout = "20s"
	}
	if c.Retry.Attempts <= 0 {
		c.Retry.Attempts = 3
	}
	if c.Retry.Interval == "" {
		c.Retry.Interval = "1s"
	}
	return c
}

// HTTPTimeoutDuration parses action HTTP timeout.
func (c ActionConfig) HTTPTimeoutDuration() time.Duration {
	d, err := time.ParseDuration(c.HTTPTimeout)
	if err != nil || d <= 0 {
		return 10 * time.Second
	}
	return d
}

// MasterKey reads the encryption key from the environment.
func (c SecurityConfig) MasterKey() ([]byte, error) {
	v := os.Getenv(c.MasterKeyEnv)
	if v == "" {
		return nil, fmt.Errorf("env %s is empty (set a 32+ byte secret)", c.MasterKeyEnv)
	}
	return []byte(v), nil
}

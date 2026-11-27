// Package config loads lynx.yaml runtime configuration.
package config

import (
	"fmt"
	"os"
	"time"

	"github.com/goccy/go-yaml"
)

// Config is the root runtime configuration.
type Config struct {
	Listen         string         `yaml:"listen"`
	TrustedProxies []string       `yaml:"trusted_proxies"`
	AllowedHosts   []string       `yaml:"allowed_hosts"`
	Postgres       PostgresConfig `yaml:"postgres"`
	Redis          RedisConfig    `yaml:"redis"`
	Security       SecurityConfig `yaml:"security"`
	Retention      RetentionConfig `yaml:"retention"`
	Ingest         IngestConfig   `yaml:"ingest"`
	Panel          PanelConfig    `yaml:"panel"`
	Action         ActionConfig   `yaml:"action"`
	GitHub         GitHubConfig   `yaml:"github"`
	MCP            MCPConfig      `yaml:"mcp"`
}

// PostgresConfig holds database DSN settings.
type PostgresConfig struct {
	DSN string `yaml:"dsn"`
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

// SecurityConfig holds auth and crypto settings.
type SecurityConfig struct {
	MasterKeyEnv string `yaml:"master_key_env"`
}

// RetentionConfig holds Event TTL. RawEvent does not expire by default.
type RetentionConfig struct {
	EventDays int `yaml:"event_days"`
}

// IngestConfig holds ingest limits.
type IngestConfig struct {
	MaxBodyBytes   int64   `yaml:"max_body_bytes"`
	MaxBatch       int     `yaml:"max_batch"`
	RatePerMinute  float64 `yaml:"rate_per_minute"`
	MaxPayloadJSON int     `yaml:"max_payload_json"`
}

// PanelConfig holds UI list defaults.
type PanelConfig struct {
	DefaultDays int `yaml:"default_days"`
}

// ActionConfig holds http_request SSRF policy.
type ActionConfig struct {
	HTTPAllowCIDRs []string `yaml:"http_allow_cidrs"`
	HTTPAllowHosts []string `yaml:"http_allow_hosts"`
	HTTPTimeout    string   `yaml:"http_timeout"`
}

// GitHubConfig holds OAuth app settings (M3).
type GitHubConfig struct {
	Enabled      bool   `yaml:"enabled"`
	ClientID     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
	WebhookSecret string `yaml:"webhook_secret"`
	RedirectURL  string `yaml:"redirect_url"`
}

// MCPConfig toggles the MCP surface.
type MCPConfig struct {
	Enabled bool `yaml:"enabled"`
}

// Default returns sane LAN defaults.
func Default() Config {
	return Config{
		Listen: "0.0.0.0:8080",
		Postgres: PostgresConfig{
			DSN: "postgres://lynx:lynx@localhost:5432/lynx?sslmode=disable",
		},
		Redis: RedisConfig{
			Addr: "localhost:6379",
		},
		Security: SecurityConfig{
			MasterKeyEnv: "LYNX_MASTER_KEY",
		},
		Retention: RetentionConfig{
			EventDays: 60,
		},
		Ingest: IngestConfig{
			MaxBodyBytes:   1 << 20,
			MaxBatch:       500,
			RatePerMinute:  600,
			MaxPayloadJSON: 256 << 10,
		},
		Panel: PanelConfig{
			DefaultDays: 7,
		},
		Action: ActionConfig{
			HTTPTimeout: "10s",
		},
	}
}

// Load reads path or returns Default if missing.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-provided config
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Retention.EventDays <= 0 {
		cfg.Retention.EventDays = 60
	}
	if cfg.Panel.DefaultDays <= 0 {
		cfg.Panel.DefaultDays = 7
	}
	if cfg.Panel.DefaultDays > cfg.Retention.EventDays {
		cfg.Panel.DefaultDays = cfg.Retention.EventDays
	}
	return cfg, nil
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

package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lynx.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoad_MissingFileReturnsDefaults_Behavior(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	require.NoError(t, err)
	require.Equal(t, "0.0.0.0:6123", Default().Listen)
	require.Equal(t, Default().Listen, cfg.Listen)
	require.Equal(t, "info", cfg.Log.Level)
	require.Equal(t, 7, cfg.Panel.DefaultDays)
	require.Equal(t, 1000, cfg.Retention.PipelineDLQMaxLen)
	require.Equal(t, "168h", cfg.Retention.PipelineDLQTTL)
	require.Equal(t, 168*time.Hour, cfg.Retention.PipelineDLQTTLDuration())
}

func TestRetention_PipelineDLQTTLDuration(t *testing.T) {
	require.Equal(t, 168*time.Hour, RetentionConfig{}.PipelineDLQTTLDuration())
	require.Equal(t, time.Duration(0), RetentionConfig{PipelineDLQTTL: "0"}.PipelineDLQTTLDuration())
	require.Equal(t, 24*time.Hour, RetentionConfig{PipelineDLQTTL: "24h"}.PipelineDLQTTLDuration())
	require.Equal(t, 168*time.Hour, RetentionConfig{PipelineDLQTTL: "nope"}.PipelineDLQTTLDuration())
}

func TestLoad_PartialFileKeepsDefaultsAndExpandsEnv_Behavior(t *testing.T) {
	t.Setenv("LYNX_TEST_DSN", "postgres://example:5432/from-env")
	path := writeConfig(t, `
listen: "127.0.0.1:9999"
postgres:
  dsn: "${LYNX_TEST_DSN}"
log:
  level: "debug"
`)
	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:9999", cfg.Listen)
	require.Equal(t, "postgres://example:5432/from-env", cfg.Postgres.DSN)
	require.Equal(t, "debug", cfg.Log.Level)
	// Keys absent from the file keep their Default values.
	require.Equal(t, Default().Redis.Addr, cfg.Redis.Addr)
	require.Equal(t, Default().Ingest.MaxBatch, cfg.Ingest.MaxBatch)
	require.Equal(t, 60, cfg.Retention.EventDays)
}

func TestLoad_ConnectorsConfig_Behavior(t *testing.T) {
	path := writeConfig(t, `
connectors:
  github:
    enabled: true
    client_id: "gh-id"
  miniflux:
    enabled: true
    endpoint: "http://miniflux:8080"
    api_key: "mf-key"
    interval: "2m"
    backfill: "24h"
  transmission:
    enabled: true
    endpoint: "http://nas:9091"
    username: "admin"
  memos:
    enabled: true
    endpoint: "http://memos:5230"
    token: "mm-token"
  gitea:
    enabled: true
    endpoint: "http://gitea:3000"
    token: "gt-token"
    repos: ["o/r"]
  shiori:
    enabled: true
    endpoint: "http://shiori:8080"
    username: "admin"
    password: "sh-pass"
  karakeep:
    enabled: true
    endpoint: "http://karakeep:3000"
    api_key: "kk-key"
  kanboard:
    enabled: true
    endpoint: "http://kanboard"
    token: "kb-token"
    project_id: 3
  fireflyiii:
    enabled: true
    endpoint: "http://firefly:8080"
    token: "ff-token"
  drone:
    enabled: true
    endpoint: "http://drone:80"
    token: "dr-token"
    repos: ["o/r"]
  trilium:
    enabled: true
    endpoint: "http://trilium:8080"
    token: "tr-token"
  nocodb:
    enabled: true
    endpoint: "http://nocodb:8080"
    token: "nc-token"
    table_id: "tbl1"
    view_id: "viw1"
  uptimekuma:
    enabled: true
    endpoint: "http://kuma:3001"
    token: "uk-token"
  netalertx:
    enabled: true
    endpoint: "http://netalertx:20211"
    token: "na-token"
  wakapi:
    enabled: true
    endpoint: "http://wakapi:3000"
    api_key: "wa-key"
`)
	cfg, err := Load(path)
	require.NoError(t, err)
	require.True(t, cfg.Connectors.GitHub.Enabled)
	require.Equal(t, "gh-id", cfg.Connectors.GitHub.ClientID)
	require.True(t, cfg.Connectors.Miniflux.Enabled)
	require.Equal(t, "mf-key", cfg.Connectors.Miniflux.APIKey)
	require.Equal(t, "http://miniflux:8080", cfg.Connectors.Miniflux.Endpoint)
	require.Equal(t, 2*time.Minute, cfg.Connectors.Miniflux.IntervalDuration(time.Minute))
	require.Equal(t, 24*time.Hour, cfg.Connectors.Miniflux.BackfillDuration())
	require.Equal(t, "admin", cfg.Connectors.Transmission.Username)
	require.Equal(t, "mm-token", cfg.Connectors.Memos.Token)
	require.Equal(t, "gt-token", cfg.Connectors.Gitea.Token)
	require.Equal(t, []string{"o/r"}, cfg.Connectors.Gitea.Repos)
	require.Equal(t, "admin", cfg.Connectors.Shiori.Username)
	require.Equal(t, "kk-key", cfg.Connectors.Karakeep.APIKey)
	require.Equal(t, 3, cfg.Connectors.Kanboard.ProjectID)
	require.Equal(t, "ff-token", cfg.Connectors.FireflyIII.Token)
	require.Equal(t, []string{"o/r"}, cfg.Connectors.Drone.Repos)
	require.Equal(t, "tr-token", cfg.Connectors.Trilium.Token)
	require.Equal(t, "tbl1", cfg.Connectors.NocoDB.TableID)
	require.Equal(t, "viw1", cfg.Connectors.NocoDB.ViewID)
	require.Equal(t, "uk-token", cfg.Connectors.UptimeKuma.Token)
	require.Equal(t, "na-token", cfg.Connectors.NetAlertX.Token)
	require.Equal(t, "wa-key", cfg.Connectors.Wakapi.APIKey)
	// Intervals below the floor are clamped.
	require.Equal(t, MinConnectorInterval, ConnectorConfig{Interval: "1s"}.IntervalDuration(time.Minute))
}

func TestLoad_NormalizeClampsPanelDays_Behavior(t *testing.T) {
	path := writeConfig(t, `
retention:
  event_days: 10
panel:
  default_days: 30
`)
	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, 10, cfg.Panel.DefaultDays, "panel days clamp to retention days")
}

func TestLoad_MetricsAndHooksDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.NoError(t, err)
	require.True(t, cfg.Metrics.EnabledOrDefault())
	require.True(t, cfg.Ingest.Hooks.EnabledOrDefault())
	require.Empty(t, cfg.Metrics.Token)
	require.Empty(t, cfg.Ingest.Hooks.HMACSecret)

	path := writeConfig(t, `
listen: "127.0.0.1:1"
metrics:
  enabled: false
  token: "m-tok"
ingest:
  hooks:
    enabled: false
    hmac_secret: "hook-secret"
`)
	cfg, err = Load(path)
	require.NoError(t, err)
	require.False(t, cfg.Metrics.EnabledOrDefault())
	require.Equal(t, "m-tok", cfg.Metrics.Token)
	require.False(t, cfg.Ingest.Hooks.EnabledOrDefault())
	require.Equal(t, "hook-secret", cfg.Ingest.Hooks.HMACSecret)
}

func TestLoad_NewIngestPipelineAndAuditDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.NoError(t, err)
	require.Equal(t, 90, cfg.Retention.AuditDays)
	require.Equal(t, "15m", cfg.Ingest.IdempotencyTTL)
	require.Equal(t, 15*time.Minute, cfg.Ingest.IdempotencyTTLDuration())
	require.True(t, cfg.Ingest.Redaction.EnabledOrDefault())
	require.True(t, cfg.Pipelines.Retry.EnabledOrDefault())
	require.Equal(t, 3, cfg.Pipelines.Retry.Attempts)
	require.Equal(t, time.Second, cfg.Pipelines.Retry.IntervalDuration())

	path := writeConfig(t, `
listen: "127.0.0.1:1"
retention:
  audit_days: 0
ingest:
  idempotency_ttl: "0"
  redaction:
    enabled: false
    keys: ["custom"]
    patterns: ["(?i)pin"]
pipelines:
  retry:
    enabled: false
    attempts: 0
    interval: "nope"
`)
	cfg, err = Load(path)
	require.NoError(t, err)
	require.Equal(t, 90, cfg.Retention.AuditDays)
	require.Equal(t, time.Duration(0), cfg.Ingest.IdempotencyTTLDuration())
	require.False(t, cfg.Ingest.Redaction.EnabledOrDefault())
	require.Equal(t, []string{"custom"}, cfg.Ingest.Redaction.Keys)
	require.False(t, cfg.Pipelines.Retry.EnabledOrDefault())
	require.Equal(t, 3, cfg.Pipelines.Retry.Attempts)
	require.Equal(t, time.Second, cfg.Pipelines.Retry.IntervalDuration())
}

func TestIdempotencyTTLDuration_ParseAndFallback(t *testing.T) {
	require.Equal(t, 15*time.Minute, IngestConfig{}.IdempotencyTTLDuration())
	require.Equal(t, time.Duration(0), IngestConfig{IdempotencyTTL: "0"}.IdempotencyTTLDuration())
	require.Equal(t, 2*time.Minute, IngestConfig{IdempotencyTTL: "2m"}.IdempotencyTTLDuration())
	require.Equal(t, 15*time.Minute, IngestConfig{IdempotencyTTL: "nope"}.IdempotencyTTLDuration())
	require.Equal(t, 15*time.Minute, IngestConfig{IdempotencyTTL: "-1s"}.IdempotencyTTLDuration())
}

func TestPipelineRetryIntervalDuration(t *testing.T) {
	require.Equal(t, time.Second, PipelineRetryConfig{}.IntervalDuration())
	require.Equal(t, 2*time.Second, PipelineRetryConfig{Interval: "2s"}.IntervalDuration())
	require.Equal(t, time.Second, PipelineRetryConfig{Interval: "0"}.IntervalDuration())
	require.Equal(t, time.Second, PipelineRetryConfig{Interval: "bad"}.IntervalDuration())
	off := false
	require.False(t, PipelineRetryConfig{Enabled: &off}.EnabledOrDefault())
	require.True(t, RedactionConfig{}.EnabledOrDefault())
}

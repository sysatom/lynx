package config

import (
	"os"
	"path/filepath"
	"testing"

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
	require.Equal(t, Default().Listen, cfg.Listen)
	require.Equal(t, "info", cfg.Log.Level)
	require.Equal(t, 7, cfg.Panel.DefaultDays)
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

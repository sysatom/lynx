package exporter

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvList_SplitsAndDedups(t *testing.T) {
	t.Setenv("LYNX_TEST_LIST", "docker.service, caddy.service;docker.service\npostgresql.service")
	require.Equal(t, []string{"docker.service", "caddy.service", "postgresql.service"}, EnvList("LYNX_TEST_LIST"))
	t.Setenv("LYNX_TEST_LIST", "  ")
	require.Nil(t, EnvList("LYNX_TEST_LIST"))
}

func TestEnvDuration_DefaultOnEmptyOrInvalid(t *testing.T) {
	t.Setenv("LYNX_TEST_DUR", "")
	require.Equal(t, time.Minute, EnvDuration("LYNX_TEST_DUR", time.Minute))
	t.Setenv("LYNX_TEST_DUR", "nope")
	require.Equal(t, time.Minute, EnvDuration("LYNX_TEST_DUR", time.Minute))
	t.Setenv("LYNX_TEST_DUR", "15s")
	require.Equal(t, 15*time.Second, EnvDuration("LYNX_TEST_DUR", time.Minute))
	t.Setenv("LYNX_TEST_DUR", "-1s")
	require.Equal(t, time.Minute, EnvDuration("LYNX_TEST_DUR", time.Minute))
}

func TestHostname_Override(t *testing.T) {
	t.Setenv("LYNX_HOSTNAME", "homelab")
	require.Equal(t, "homelab", Hostname())
}

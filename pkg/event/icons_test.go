package event

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIconForSource(t *testing.T) {
	require.Equal(t, IconDocker, IconForSource("docker"))
	require.Equal(t, IconGitHub, IconForSource("GitHub"))
	require.Equal(t, IconMiniflux, IconForSource(" miniflux "))
	require.Equal(t, IconDemo, IconForSource("demo"))
	require.Equal(t, IconDefault, IconForSource(""))
	require.Equal(t, IconDefault, IconForSource("   "))
	require.Equal(t, "custom-exporter", IconForSource("custom-exporter"))
}

package event

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestIconAssetPath(t *testing.T) {
	require.Equal(t, "/static/img/sources/docker.svg", IconAssetPath("docker"))
	require.Equal(t, "/static/img/sources/miniflux.svg", IconAssetPath("Miniflux"))
	require.Equal(t, "/static/img/sources/event.svg", IconAssetPath(""))
	require.Equal(t, "/static/img/sources/event.svg", IconAssetPath("custom-exporter"))
}

func TestKnownSourcesHaveIconAssets(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "public", "img", "sources")
	keys := map[string]struct{}{IconDefault: {}}
	for _, icon := range sourceIcons {
		keys[icon] = struct{}{}
	}
	for icon := range keys {
		path := filepath.Join(dir, icon+".svg")
		st, err := os.Stat(path)
		require.NoError(t, err, path)
		require.Positive(t, st.Size(), path)
	}
}

package version

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestString_PrefersInjectedReleaseVersion(t *testing.T) {
	original := Version
	Version = "v1.2.3"
	defer func() { Version = original }()

	require.Equal(t, "v1.2.3", String())
}

func TestString_FallsBackToDevBuildInfo(t *testing.T) {
	original := Version
	Version = ""
	defer func() { Version = original }()

	require.True(t, strings.HasPrefix(String(), "dev"), "got %q", String())
}

func TestString_TreatsDevMarkerAsUnreleased(t *testing.T) {
	original := Version
	Version = "dev"
	defer func() { Version = original }()

	require.True(t, strings.HasPrefix(String(), "dev"), "got %q", String())
}

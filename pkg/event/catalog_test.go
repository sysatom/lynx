package event

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalog_RenderTitle_PrefersIngestTitle(t *testing.T) {
	c := DefaultCatalog()
	got := c.RenderTitle("demo.ping", "Custom", nil)
	require.Equal(t, "Custom", got)
}

func TestCatalog_RenderTitle_UsesTemplate(t *testing.T) {
	c := DefaultCatalog()
	got := c.RenderTitle("docker.container.started", "", map[string]any{
		"Action": "start",
		"Name":   "nginx",
	})
	require.Equal(t, "Container start: nginx", got)
}

func TestCatalog_Lookup_Fallback(t *testing.T) {
	c := DefaultCatalog()
	e := c.Lookup("unknown.type")
	require.Equal(t, "unknown.type", e.TitleTemplate)
	require.Equal(t, SeverityInfo, e.Severity)
}

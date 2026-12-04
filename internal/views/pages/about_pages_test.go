package pages

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAboutPage_RendersFactualCopyWithoutNavLink(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, AboutPage("csrf-token", "v1.2.3").Render(context.Background(), &buf))
	html := buf.String()
	require.NotContains(t, html, `class="nav-link is-active" aria-current="page" href="/app/about"`)
	require.NotContains(t, html, `class="nav-link" href="/app/about"`)
	require.Contains(t, html, `<a href="/app/about">About</a>`)
	require.Contains(t, html, "Lynx is an event hub for homelab and LAN use.")
	require.Contains(t, html, "Lynx collects application events and can run automated pipelines when matching events arrive.")
	require.NotContains(t, html, "immutable RawEvents")
	require.NotContains(t, html, "projected 1:1")
	require.NotContains(t, html, "closed step set")
	require.Contains(t, html, `class="code-chip">notify</code>`)
	require.Contains(t, html, `class="code-chip">http_request</code>`)
	require.Contains(t, html, `class="code-chip">set</code>`)
	require.Contains(t, html, `class="code-chip">condition</code>`)
	require.Contains(t, html, `class="code-chip">stop</code>`)
	require.Contains(t, html, "v1.2.3")
	require.Contains(t, html, "0.0.0.0:6123")
	require.Contains(t, html, `class="code-chip">lynx.yaml</code>`)
	require.Contains(t, html, `href="https://github.com/sysatom/lynx"`)
	require.Contains(t, html, "github.com/sysatom/lynx ↗")
	require.Contains(t, html, `href="https://github.com/sysatom/lynx/tree/master/docs/user-guide"`)
	require.Contains(t, html, "User Guide ↗")
	require.Contains(t, html, "Do not port-forward Lynx to the public Internet without a TLS reverse proxy.")
	require.Contains(t, html, `class="alert alert-warning about-warning"`)
	require.Contains(t, html, `class="about-warning-icon"`)
	require.Contains(t, html, `</div></div><div class="alert alert-warning about-warning"`)
	require.NotContains(t, html, "MIT License")
	require.NotContains(t, html, "Apache License")
}

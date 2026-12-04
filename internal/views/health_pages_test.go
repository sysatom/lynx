package views

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHealthPage_RendersCounters(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{
		OutboxDepth: 2, DLQDepth: 0, RawEvents: 10, Events: 9,
		GeneratedAt: time.Date(2026, 12, 4, 6, 30, 0, 0, time.UTC),
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Outbox depth")
	require.Contains(t, html, ">2<")
	require.Contains(t, html, "Queued")
	require.Contains(t, html, "Pipeline DLQ")
	require.Contains(t, html, "Inspect ↗")
	require.Contains(t, html, `href="/app/pipeline-dlq"`)
	require.Contains(t, html, "Raw Events")
	require.NotContains(t, html, "RawEvents")
	require.Contains(t, html, ">10<")
	require.Contains(t, html, ">9<")
	require.Contains(t, html, "Stored")
	require.Contains(t, html, "Projected")
	require.Contains(t, html, "No recent errors")
	require.NotContains(t, html, "No action needed")
	require.Contains(t, html, `class="app-status is-connected">OK</span>`)
	require.Contains(t, html, "Updated")
	require.Contains(t, html, `href="/app/health">Refresh</a>`)
	require.Contains(t, html, `href="/healthz"`)
	require.Contains(t, html, "/healthz JSON")
	require.Contains(t, html, `href="/readyz"`)
	require.Contains(t, html, "/readyz JSON")
	require.NotContains(t, html, "Redis Stream")
	require.NotContains(t, html, "metrics.token")
	require.Contains(t, html, "Do not port-forward Lynx to the public Internet without a TLS reverse proxy.")
	require.NotContains(t, html, "Exporter status is inferred")
	require.Contains(t, html, `onclick="lynxDismissHealthHint()"`)
	require.Contains(t, html, "/static/js/health.js")
}

func TestHealthPage_ShowsDependencyStatusAndReadyz(t *testing.T) {
	var buf bytes.Buffer
	ok, down := true, false
	page := HealthPage(HealthPageData{
		PostgresUp: &ok, RedisStreamUp: &down,
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/readyz"`)
	require.Contains(t, html, "/readyz JSON")
	require.Contains(t, html, "Postgres")
	require.Contains(t, html, "Redis Stream")
	require.Contains(t, html, `class="app-status is-error">Down</span>`)
	require.Contains(t, html, `class="app-status is-starting">Attention</span>`)
	require.Contains(t, html, "/metrics")
	require.Contains(t, html, "metrics.token")
	require.NotContains(t, html, `href="/metrics"`)
}

func TestHealthPage_ShowsAttentionWhenDLQHeld(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{DLQDepth: 3, RecentErrors: []HealthErrorRow{
		{Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Message: "outbox drain failed", Caller: "outbox.go:99"},
	}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="app-status is-starting">Attention</span>`)
	require.Contains(t, html, "Held")
	require.NotContains(t, html, "No recent errors")
}

func TestHealthPage_RendersRecentErrors(t *testing.T) {
	var buf bytes.Buffer
	page := HealthPage(HealthPageData{RecentErrors: []HealthErrorRow{
		{Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Message: "outbox drain failed", Caller: "outbox.go:99"},
	}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Recent errors")
	require.Contains(t, html, "outbox drain failed")
	require.Contains(t, html, "outbox.go:99")
}

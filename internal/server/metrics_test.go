package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

func TestTokenEqual(t *testing.T) {
	require.True(t, tokenEqual("abc", "abc"))
	require.False(t, tokenEqual("abc", "abd"))
	require.False(t, tokenEqual("abc", "ab"))
	require.False(t, tokenEqual("abc", ""))
	require.False(t, tokenEqual("", "abc"))
	require.False(t, tokenEqual("", ""))
}

func TestPromLabelEscapes(t *testing.T) {
	require.Equal(t, `a\\b\"c\n`, promLabel("a\\b\"c\n"))
}

func TestHandleMetrics_DefaultOpenAndTokenAndDisabled(t *testing.T) {
	cfg := config.Default()
	a := &App{cfg: cfg}
	app := fiber.New()
	app.Get("/metrics", a.handleMetrics)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/metrics", http.NoBody))
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "text/plain; version=0.0.4; charset=utf-8", resp.Header.Get("Content-Type"))
	text := string(body)
	require.Contains(t, text, "lynx_up 1")
	require.Contains(t, text, `lynx_dependency_up{name="postgres"} 0`)
	require.Contains(t, text, `lynx_dependency_up{name="redis_stream"} 0`)
	require.Contains(t, text, `lynx_ingest_events_total{result="received"}`)
	require.Contains(t, text, "go_goroutines")
	require.Contains(t, text, "go_memstats_heap_inuse_bytes")

	a.cfg.Metrics.Token = "s3cret"
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/metrics", http.NoBody))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	require.Equal(t, "Bearer", resp.Header.Get("WWW-Authenticate"))

	req := httptest.NewRequest(http.MethodGet, "/metrics", http.NoBody)
	req.Header.Set("Authorization", "Bearer s3cret")
	resp, err = app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	off := false
	a.cfg.Metrics.Enabled = &off
	req = httptest.NewRequest(http.MethodGet, "/metrics", http.NoBody)
	req.Header.Set("Authorization", "Bearer s3cret")
	resp, err = app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestHandleReadyz_FailsWhenDependenciesDown(t *testing.T) {
	a := &App{cfg: config.Default()}
	app := fiber.New()
	app.Get("/readyz", a.handleReadyz)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/readyz", http.NoBody))
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.Contains(t, string(body), `"ready":false`)
	require.Contains(t, string(body), `"postgres":"down"`)
	require.Contains(t, string(body), `"redis_stream":"down"`)
}

func TestHandleIngestHook_AuthAndEmptyAlerts(t *testing.T) {
	cfg := config.Default()
	cfg.Ingest.Hooks.HMACSecret = "hook-secret"
	a := &App{cfg: cfg}
	app := fiber.New()
	app.Post("/api/v1/ingest/hooks/:preset", a.handleIngestHook)

	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/ingest/hooks/alertmanager", strings.NewReader(`{"alerts":[]}`)))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/hooks/alertmanager", strings.NewReader(`{"alerts":[]}`))
	req.Header.Set("X-Lynx-Signature", "deadbeef")
	resp, err = app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	body := []byte(`{"alerts":[]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/ingest/hooks/alertmanager", strings.NewReader(string(body)))
	req.Header.Set("X-Lynx-Signature", hookTestSign("hook-secret", body))
	resp, err = app.Test(req)
	require.NoError(t, err)
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, string(got), `"results"`)

	resp, err = app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/ingest/hooks/unknown-vendor", strings.NewReader(`{}`)))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)

	off := false
	a.cfg.Ingest.Hooks.Enabled = &off
	req = httptest.NewRequest(http.MethodPost, "/api/v1/ingest/hooks/generic", strings.NewReader(`{}`))
	req.Header.Set("X-Lynx-Signature", hookTestSign("hook-secret", []byte(`{}`)))
	resp, err = app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

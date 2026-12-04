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

func clearHookHMACLimiters() {
	ingestLimiters.Range(func(k, _ any) bool {
		if s, ok := k.(string); ok && strings.HasPrefix(s, "hook-hmac:") {
			ingestLimiters.Delete(k)
		}
		return true
	})
}

func TestHandleIngestHook_HMACOnlyRateLimitedPerIP(t *testing.T) {
	clearHookHMACLimiters()
	t.Cleanup(clearHookHMACLimiters)
	cfg := config.Default()
	cfg.Ingest.RatePerMinute = 1
	cfg.Ingest.Hooks.HMACSecret = "hook-secret"
	a := &App{cfg: cfg}
	app := fiber.New()
	app.Post("/api/v1/ingest/hooks/:preset", a.handleIngestHook)

	body := `{"alerts":[]}`
	sig := hookTestSign("hook-secret", []byte(body))
	post := func(remote string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/hooks/alertmanager", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Lynx-Signature", sig)
		req.RemoteAddr = remote
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp
	}

	const ip = "203.0.113.50:1234"
	resp := post(ip)
	require.Equal(t, http.StatusOK, resp.StatusCode, "first HMAC request should be allowed")
	_ = resp.Body.Close()

	resp = post(ip)
	require.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Contains(t, string(raw), "rate limit")
	// Fiber's app.Test reports c.IP() as 0.0.0.0, so per-IP isolation
	// cannot be asserted here. Production requests use the real remote IP
	// as the limiter key (hook-hmac:<ip>).
}

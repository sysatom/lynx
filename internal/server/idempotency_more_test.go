package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/event"
)

func TestIngestIdempotencyHeader(t *testing.T) {
	app := fiber.New()
	var key string
	var herr error
	app.Post("/", func(c fiber.Ctx) error {
		key, herr = ingestIdempotencyHeader(c, "X-GitHub-Delivery")
		if herr != nil {
			return herr
		}
		return c.SendStatus(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Header.Set("Idempotency-Key", "  replay-1  ")
	resp, err := app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.NoError(t, herr)
	require.Equal(t, "replay-1", key)

	req = httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Header.Set("X-GitHub-Delivery", "gh-delivery")
	resp, err = app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, "gh-delivery", key)

	req = httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	resp, err = app.Test(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Empty(t, key)

	req = httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Header.Set("Idempotency-Key", strings.Repeat("k", maxIdempotencyKeyLen+1))
	resp, err = app.Test(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.Contains(t, string(body), "too long")
}

func TestLookupIngestIdempotency_DisabledOrEmpty(t *testing.T) {
	app := fiber.New()
	a := &App{cfg: config.Config{Ingest: config.IngestConfig{IdempotencyTTL: "0"}}}
	var results []event.WriteResult
	var ok bool
	var err error
	app.Post("/", func(c fiber.Ctx) error {
		results, ok, err = a.lookupIngestIdempotency(c, "tok", "any")
		return c.SendStatus(http.StatusNoContent)
	})
	resp, reqErr := app.Test(httptest.NewRequest(http.MethodPost, "/", http.NoBody))
	require.NoError(t, reqErr)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.False(t, ok)
	require.Nil(t, results)

	a.cfg.Ingest.IdempotencyTTL = "15m"
	app.Post("/empty", func(c fiber.Ctx) error {
		results, ok, err = a.lookupIngestIdempotency(c, "", "key")
		return c.SendStatus(http.StatusNoContent)
	})
	resp, reqErr = app.Test(httptest.NewRequest(http.MethodPost, "/empty", http.NoBody))
	require.NoError(t, reqErr)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.False(t, ok)
}

func TestStoreIngestIdempotency_DisabledIsNoop(t *testing.T) {
	a := &App{cfg: config.Config{Ingest: config.IngestConfig{IdempotencyTTL: "0"}}}
	app := fiber.New()
	app.Post("/", func(c fiber.Ctx) error {
		a.storeIngestIdempotency(c, "tok", "key", []event.WriteResult{{RawEventID: "re", Created: true}})
		return c.SendStatus(http.StatusNoContent)
	})
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/", http.NoBody))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestWriteResultCountsAndHookPrincipal(t *testing.T) {
	created, dup := writeResultCounts([]event.WriteResult{
		{Created: true}, {Created: false}, {Created: true},
	})
	require.Equal(t, 2, created)
	require.Equal(t, 1, dup)
	require.Empty(t, hookIdempotencyPrincipal(nil, false))
	require.Equal(t, "hook-hmac", hookIdempotencyPrincipal(nil, true))
	require.Equal(t, "tok-1", hookIdempotencyPrincipal(&store.APITokenMeta{ID: "tok-1"}, true))
}

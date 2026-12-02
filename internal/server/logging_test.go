package server

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/flog"
)

// captureFlog runs fn with flog bound to a pipe and returns its JSON output.
func captureFlog(t *testing.T, level string, run func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	flog.Init(flog.Config{Level: level, JSONOutput: true})
	run()

	require.NoError(t, w.Close())
	os.Stdout = old
	out, err := io.ReadAll(r)
	require.NoError(t, err)
	return string(out)
}

func TestJSONError_LogsServerErrors_Behavior(t *testing.T) {
	out := captureFlog(t, "info", func() {
		app := fiber.New(fiber.Config{ErrorHandler: jsonError})
		app.Get("/boom", func(fiber.Ctx) error {
			return errors.New("boom")
		})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/boom", http.NoBody))
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
	require.Contains(t, out, `"module":"server"`)
	require.Contains(t, out, `"level":"error"`)
	require.Contains(t, out, `"path":"/boom"`)
	require.Contains(t, out, `"status":500`)
	require.Contains(t, out, `"error":"boom"`)
	require.Contains(t, out, "http handler error")
}

func TestJSONError_ClientErrorsStayDebug_Behavior(t *testing.T) {
	out := captureFlog(t, "info", func() {
		app := fiber.New(fiber.Config{ErrorHandler: jsonError})
		app.Get("/nope", func(fiber.Ctx) error {
			return fiber.NewError(http.StatusBadRequest, "bad input")
		})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/nope", http.NoBody))
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
	require.NotContains(t, out, "http handler rejected")
}

func TestAccessLog_LogsRequest_Behavior(t *testing.T) {
	out := captureFlog(t, "debug", func() {
		app := fiber.New()
		app.Use(accessLog)
		app.Get("/ping", func(c fiber.Ctx) error {
			return c.SendString("ok")
		})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/ping", http.NoBody))
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})
	require.Contains(t, out, `"module":"server"`)
	require.Contains(t, out, `"method":"GET"`)
	require.Contains(t, out, `"path":"/ping"`)
	require.Contains(t, out, `"duration_ms"`)
	require.Contains(t, out, "http request")
}

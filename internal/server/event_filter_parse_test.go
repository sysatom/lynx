package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	views "github.com/sysatom/lynx/internal/views/pages"
)

func TestParseEventFilter(t *testing.T) {
	app := fiber.New()
	var got views.EventFilter
	app.Get("/app/events", func(c fiber.Ctx) error {
		got = parseEventFilter(c)
		return c.SendStatus(fiber.StatusOK)
	})

	t.Run("reads source and view params", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/app/events?q=%20disk%20&type=docker.health&source=miniflux&severity=critical&status=unread&group=source&hide=a,,a,b", nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, views.EventFilter{
			Search:   "disk",
			Type:     "docker.health",
			Source:   "miniflux",
			Severity: "critical",
			Status:   "unread",
			Group:    "source",
			Hidden:   []string{"a", "b"},
		}, got)
	})

	t.Run("ignores unknown severity status and group", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/app/events?severity=nope&status=pending&group=severity&hide=x&source=docker", nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, views.EventFilter{Source: "docker"}, got)
	})
}

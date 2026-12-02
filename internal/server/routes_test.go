package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
)

func TestRoot_RedirectsToWebUI(t *testing.T) {
	fiberApp := fiber.New()
	fiberApp.Get("/", (&App{}).handleRoot)

	resp, err := fiberApp.Test(httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/app/", resp.Header.Get("Location"))
}

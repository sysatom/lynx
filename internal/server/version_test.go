package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/version"
)

func TestHandleVersion_ReturnsBuildtagsAndBuildstamp(t *testing.T) {
	t.Parallel()
	app := fiber.New()
	app.Get("/version", handleVersion)

	req := httptest.NewRequest(http.MethodGet, "/version", http.NoBody)
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var payload map[string]string
	require.NoError(t, sonic.Unmarshal(body, &payload))
	require.Equal(t, version.Buildtags, payload["version"])
	require.Equal(t, version.Buildstamp, payload["buildstamp"])
}

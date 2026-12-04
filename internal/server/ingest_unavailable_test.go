package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
)

func TestIsUnavailable(t *testing.T) {
	require.False(t, isUnavailable(nil))
	require.False(t, isUnavailable(errors.New("invalid payload")))
	require.False(t, isUnavailable(errors.New("duplicate event")))
	require.True(t, isUnavailable(context.DeadlineExceeded))
	require.True(t, isUnavailable(context.Canceled))
	require.True(t, isUnavailable(io.EOF))
	require.True(t, isUnavailable(&net.OpError{Op: "dial", Err: errors.New("connection refused")}))
	require.True(t, isUnavailable(errors.New("pq: sorry, too many clients already")))
	require.True(t, isUnavailable(errors.New("the database system is starting up")))
	require.True(t, isUnavailable(errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")))
}

func TestIngestStoreError_Sets503AndRetryAfter(t *testing.T) {
	app := fiber.New()
	app.Post("/x", func(c fiber.Ctx) error {
		return ingestStoreError(c, errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"))
	})
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/x", http.NoBody))
	require.NoError(t, err)
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.Equal(t, "5", resp.Header.Get("Retry-After"))
	_ = resp.Body.Close()
}

func TestIngestStoreError_ValidationStays400(t *testing.T) {
	app := fiber.New()
	app.Post("/x", func(c fiber.Ctx) error {
		return ingestStoreError(c, errors.New("payload too large"))
	})
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/x", http.NoBody))
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.Empty(t, resp.Header.Get("Retry-After"))
	_ = resp.Body.Close()
}

package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/store"
)

func TestRecordAudit_InsertFailureDoesNotBlock(t *testing.T) {
	orig := insertAuditEvent
	t.Cleanup(func() { insertAuditEvent = orig })
	var got store.AuditEvent
	insertAuditEvent = func(_ *store.Store, _ context.Context, ev store.AuditEvent) error {
		got = ev
		return errors.New("db down")
	}

	a := &App{}
	app := fiber.New()
	app.Post("/", func(c fiber.Ctx) error {
		c.Locals("user_id", "user-1")
		a.recordAudit(c, store.AuditEvent{Action: "login", Result: store.AuditResultFailure})
		return c.SendStatus(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Header.Set("User-Agent", "lynx-test-agent")
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.Equal(t, "login", got.Action)
	require.Equal(t, store.AuditResultFailure, got.Result)
	require.Equal(t, "user-1", got.ActorID)
	require.Equal(t, "lynx-test-agent", got.UserAgent)
	require.NotContains(t, got.UserAgent, "password")
}

func TestRecordAudit_DefaultsResultToSuccess(t *testing.T) {
	orig := insertAuditEvent
	t.Cleanup(func() { insertAuditEvent = orig })
	var got store.AuditEvent
	insertAuditEvent = func(_ *store.Store, _ context.Context, ev store.AuditEvent) error {
		got = ev
		return nil
	}
	a := &App{}
	app := fiber.New()
	app.Post("/", func(c fiber.Ctx) error {
		a.recordAudit(c, store.AuditEvent{Action: "token.create", TargetType: "token", TargetName: "ci"})
		return c.SendStatus(http.StatusNoContent)
	})
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/", http.NoBody))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, store.AuditResultSuccess, got.Result)
	require.Equal(t, "token.create", got.Action)
	require.Equal(t, "ci", got.TargetName)
}

func TestAuditFilter(t *testing.T) {
	app := fiber.New()
	var action, result string
	app.Get("/audit", func(c fiber.Ctx) error {
		action, result = auditFilter(c)
		return c.SendStatus(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/audit?action=login&result=FAILURE", http.NoBody)
	resp, err := app.Test(req)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, "login", action)
	require.Equal(t, store.AuditResultFailure, result)

	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/audit?result=nope", http.NoBody))
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	require.Empty(t, action)
	require.Empty(t, result)
}

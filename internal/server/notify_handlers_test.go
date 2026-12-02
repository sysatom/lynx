package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/notify"
)

func TestParseNotifyChannelBody_ValidatesKindsAndRequiredFields(t *testing.T) {
	_, _, _, _, err := parseNotifyChannelBody(notifyChannelBody{Name: "", Kind: "inapp"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "name required")

	_, _, _, _, err = parseNotifyChannelBody(notifyChannelBody{Name: "x", Kind: "sms"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "kind must be")

	_, _, _, _, err = parseNotifyChannelBody(notifyChannelBody{Name: "hook", Kind: "webhook", Config: map[string]any{}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "webhook url required")

	_, _, _, _, err = parseNotifyChannelBody(notifyChannelBody{Name: "n", Kind: "ntfy", Config: map[string]any{"url": "https://ntfy.sh"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "ntfy url and topic required")

	_, _, _, _, err = parseNotifyChannelBody(notifyChannelBody{Name: "mail", Kind: "email", Config: map[string]any{"from": "a@b.c"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "email smtp, from, and to are required")

	id, name, kind, cfg, err := parseNotifyChannelBody(notifyChannelBody{
		Name: "  inbox  ", Kind: string(notify.KindInApp), Config: map[string]any{"url": "ignored"},
	})
	require.NoError(t, err)
	require.Empty(t, id)
	require.Equal(t, "inbox", name)
	require.Equal(t, "inapp", kind)
	require.JSONEq(t, `{}`, string(cfg))

	_, _, _, cfg, err = parseNotifyChannelBody(notifyChannelBody{
		Name: "hook", Kind: "webhook", Config: map[string]any{"url": " https://example.com/hook "},
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"url":"https://example.com/hook"}`, string(cfg))
}

func TestNotifyChannelEnabled_OmitsKeepFallback(t *testing.T) {
	on, off := true, false
	require.True(t, notifyChannelEnabled(nil, true))
	require.False(t, notifyChannelEnabled(nil, false))
	require.True(t, notifyChannelEnabled(&on, false))
	require.False(t, notifyChannelEnabled(&off, true))
}

func TestNotifyChannelNameConflict_CreateAndRename(t *testing.T) {
	require.NoError(t, notifyChannelNameConflict("", nil))
	require.NoError(t, notifyChannelNameConflict("a", &store.NotifyChannel{ID: "a", Name: "n"}))

	err := notifyChannelNameConflict("", &store.NotifyChannel{ID: "a", Name: "n"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "already exists")

	err = notifyChannelNameConflict("a", &store.NotifyChannel{ID: "b", Name: "taken"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "already exists")
}

func TestNotifyChannelConfigView_RedactsPasswordAndDecodesObject(t *testing.T) {
	cfg, hasPassword, err := notifyChannelConfigView("email", json.RawMessage(`{"smtp":"s","from":"a","to":"b","password":"secret"}`))
	require.NoError(t, err)
	require.True(t, hasPassword)
	require.Equal(t, "s", cfg["smtp"])
	require.Empty(t, cfg["password"])

	cfg, hasPassword, err = notifyChannelConfigView("webhook", json.RawMessage(`{"url":"https://example.com/hook"}`))
	require.NoError(t, err)
	require.False(t, hasPassword)
	require.Equal(t, "https://example.com/hook", cfg["url"])
}

func TestFiberJSON_NotifyChannelConfigEncodesAsObject(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error {
		cfg, hasPassword, err := notifyChannelConfigView("email", json.RawMessage(`{"smtp":"s","from":"a","to":"b","password":"secret"}`))
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"config": cfg, "has_password": hasPassword})
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"config":{"from":"a","password":"","smtp":"s","to":"b"},"has_password":true}`, string(body))
}

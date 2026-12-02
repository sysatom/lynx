package server

import (
	"testing"

	"github.com/stretchr/testify/require"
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

package partials

import (
	"encoding/json"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/notify"
)

// NotifyChannelSummary describes a channel destination without secrets.
func NotifyChannelSummary(kind string, config json.RawMessage) string {
	switch notify.ChannelKind(kind) {
	case notify.KindInApp:
		return "In-app inbox"
	case notify.KindWebhook:
		return firstNonEmpty(jsonStringField(config, "url"), "Webhook")
	case notify.KindNtfy:
		return joinOrFallback(jsonStringField(config, "topic"), " @ ", jsonStringField(config, "url"), "ntfy")
	case notify.KindEmail:
		return joinOrFallback(jsonStringField(config, "to"), " via ", jsonStringField(config, "smtp"), "Email")
	default:
		return kind
	}
}

func firstNonEmpty(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

func joinOrFallback(left, sep, right, fallback string) string {
	switch {
	case left != "" && right != "":
		return left + sep + right
	case left != "":
		return left
	case right != "":
		return right
	default:
		return fallback
	}
}

// RedactNotifyChannelConfig strips secrets from channel config JSON.
func RedactNotifyChannelConfig(kind string, config json.RawMessage) json.RawMessage {
	if notify.ChannelKind(kind) != notify.KindEmail || len(config) == 0 {
		if len(config) == 0 {
			return json.RawMessage("{}")
		}
		return config
	}
	var m map[string]any
	if err := sonic.Unmarshal(config, &m); err != nil || m == nil {
		return json.RawMessage("{}")
	}
	if _, ok := m["password"]; ok {
		m["password"] = ""
	}
	out, err := sonic.Marshal(m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return out
}

// NotifyChannelHasPassword reports whether an email channel stores a password.
func NotifyChannelHasPassword(kind string, config json.RawMessage) bool {
	if notify.ChannelKind(kind) != notify.KindEmail {
		return false
	}
	return jsonStringField(config, "password") != ""
}

func jsonStringField(config json.RawMessage, key string) string {
	if len(config) == 0 {
		return ""
	}
	var m map[string]any
	if err := sonic.Unmarshal(config, &m); err != nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

func NoticeItemClass(read bool) string {
	if read {
		return "card notice-item"
	}
	return "card notice-item is-unread"
}

func EnabledAttr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// NotifyKindLabel is a short display label for a channel kind.
func NotifyKindLabel(kind string) string {
	switch kind {
	case "inapp":
		return "In-app"
	case "webhook":
		return "Webhook"
	case "ntfy":
		return "ntfy"
	case "email":
		return "Email"
	default:
		return kind
	}
}

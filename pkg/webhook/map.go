package webhook

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
)

// Request is a parsed webhook used by the preset mappers.
type Request struct {
	Preset  string
	Headers func(string) string
	Query   func(string) string
	Body    []byte
	Payload any
}

// MapOptions are optional field overrides and JSON-path mappings for
// the generic preset. Query keys use the same names: source, type,
// title, severity, external_id, and *_path.
type MapOptions struct {
	Source       string
	Type         string
	Title        string
	Severity     string
	ExternalID   string
	SourcePath   string
	TypePath     string
	TitlePath    string
	SeverityPath string
	ExternalPath string
	OccurredPath string
}

// NormalizeSeverity maps common incoming values to catalog severities.
func NormalizeSeverity(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "info", "information", "ok", "none", "debug":
		return "info"
	case "warn", "warning":
		return "warning"
	case "error", "err", "high":
		return "error"
	case "critical", "crit", "fatal", "emergency", "disaster", "page":
		return "critical"
	default:
		return ""
	}
}

func applyOverrides(item event.IngestItem, payload any, opt MapOptions) (event.IngestItem, string) {
	if opt.Source != "" {
		item.Source = opt.Source
	}
	if s := LookupString(payload, opt.SourcePath); s != "" {
		item.Source = s
	}
	if opt.Type != "" {
		item.Type = opt.Type
	}
	if s := LookupString(payload, opt.TypePath); s != "" {
		item.Type = s
	}
	if opt.Title != "" {
		item.Title = opt.Title
	}
	if s := LookupString(payload, opt.TitlePath); s != "" {
		item.Title = s
	}
	if opt.ExternalID != "" {
		item.ExternalID = opt.ExternalID
	}
	if s := LookupString(payload, opt.ExternalPath); s != "" {
		item.ExternalID = s
	}
	if t, ok := parseTime(LookupString(payload, opt.OccurredPath)); ok {
		item.OccurredAt = &t
	}
	sev := NormalizeSeverity(opt.Severity)
	if s := NormalizeSeverity(LookupString(payload, opt.SeverityPath)); s != "" {
		sev = s
	}
	return item, sev
}

func applyOptions(item event.IngestItem, payload any, opt MapOptions) event.IngestItem {
	item, sev := applyOverrides(item, payload, opt)
	if item.Type == "" && item.Source != "" {
		if sev != "" {
			item.Type = item.Source + ".event." + sev
		} else {
			item.Type = item.Source + ".event"
		}
	}
	if item.Source == "" {
		item.Source = "webhook"
	}
	if item.Type == "" {
		item.Type = "webhook.event"
	}
	if item.ExternalID == "" {
		item.ExternalID = fingerprint(item.Source, item.Type, payload)
	}
	if len(item.Payload) == 0 {
		item.Payload = mustJSON(payload)
	}
	return item
}

func fingerprint(parts ...any) string {
	h := sha256.New()
	for _, p := range parts {
		raw, err := sonic.Marshal(p)
		if err != nil {
			_, _ = h.Write([]byte(stringify(p)))
			continue
		}
		_, _ = h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func mustJSON(v any) []byte {
	if v == nil {
		return []byte("{}")
	}
	switch t := v.(type) {
	case []byte:
		if jsonValid(t) {
			return t
		}
	case string:
		b := []byte(t)
		if jsonValid(b) {
			return b
		}
	}
	raw, err := sonic.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return raw
}

func jsonValid(b []byte) bool {
	var v any
	return sonic.Unmarshal(b, &v) == nil
}

func parseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func headerOrQuery(req Request, names ...string) string {
	for _, name := range names {
		if req.Headers != nil {
			if v := strings.TrimSpace(req.Headers(name)); v != "" {
				return v
			}
		}
		if req.Query != nil {
			if v := strings.TrimSpace(req.Query(name)); v != "" {
				return v
			}
		}
	}
	return ""
}

func stringMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func strField(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if s := strings.TrimSpace(stringify(m[k])); s != "" && s != "<nil>" {
			if _, ok := m[k]; ok && m[k] != nil {
				if str, ok := m[k].(string); ok {
					return strings.TrimSpace(str)
				}
				return strings.TrimSpace(stringify(m[k]))
			}
		}
	}
	return ""
}

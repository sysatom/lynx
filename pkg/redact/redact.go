// Package redact masks sensitive JSON object keys before a RawEvent is stored.
package redact

import (
	"regexp"
	"strings"

	"github.com/bytedance/sonic"
)

// Placeholder is written in place of a redacted value.
const Placeholder = "***"

const maxDepth = 16
const maxVisits = 10000

// defaultExact are case-insensitive key names that are always masked
// when redaction is enabled.
var defaultExact = map[string]struct{}{
	"authorization":        {},
	"proxy-authorization":  {},
	"cookie":               {},
	"set-cookie":           {},
	"x-api-key":            {},
	"x-api-token":          {},
	"x-auth-token":         {},
	"api-key":              {},
	"api_key":              {},
	"apikey":               {},
	"access-token":         {},
	"access_token":         {},
	"refresh-token":        {},
	"refresh_token":        {},
	"id-token":             {},
	"id_token":             {},
	"client-secret":        {},
	"client_secret":        {},
	"password":             {},
	"passwd":               {},
	"secret":               {},
	"token":                {},
	"private_key":          {},
	"private-key":          {},
	"ssh-key":              {},
	"ssh_key":              {},
	"www-authenticate":     {},
	"bearer":               {},
	"x-amz-security-token": {},
	"x-csrf-token":         {},
	"x-csrftoken":          {},
	"csrf_token":           {},
	"sessionid":            {},
	"jwt":                  {},
	"auth":                 {},
	"credentials":          {},
}

// defaultSuffixes match the end of a normalized key (so db_password is
// masked without listing every variant).
var defaultSuffixes = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"authorization",
	"cookie",
	"api-key",
	"api_key",
	"apikey",
	"private_key",
	"private-key",
	"client_secret",
	"client-secret",
	"access_token",
	"access-token",
}

// Config controls payload redaction. Zero value with Enabled false is a no-op.
type Config struct {
	Enabled  bool
	Extra    []string
	Patterns []*regexp.Regexp
}

// Payload masks secret-looking keys in a JSON object or array. Non-JSON
// or scalar payloads are returned unchanged. The input is not modified
// when nothing matches. Pre-redaction values are never logged.
func Payload(raw []byte, cfg Config) []byte {
	if !cfg.Enabled || len(raw) == 0 {
		return raw
	}
	var v any
	if err := sonic.Unmarshal(raw, &v); err != nil {
		return raw
	}
	visits := 0
	changed := redactValue(v, cfg, 0, &visits)
	if !changed {
		return raw
	}
	out, err := sonic.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

func redactValue(v any, cfg Config, depth int, visits *int) bool {
	if depth > maxDepth || *visits > maxVisits {
		return false
	}
	switch t := v.(type) {
	case map[string]any:
		return redactMap(t, cfg, depth, visits)
	case []any:
		changed := false
		for _, el := range t {
			*visits++
			if redactValue(el, cfg, depth+1, visits) {
				changed = true
			}
		}
		return changed
	default:
		return false
	}
}

func redactMap(m map[string]any, cfg Config, depth int, visits *int) bool {
	changed := false
	for k, val := range m {
		*visits++
		if *visits > maxVisits {
			return changed
		}
		if matchKey(k, cfg) {
			if s, ok := val.(string); ok && s == Placeholder {
				continue
			}
			m[k] = Placeholder
			changed = true
			continue
		}
		if redactValue(val, cfg, depth+1, visits) {
			changed = true
		}
	}
	return changed
}

func matchKey(key string, cfg Config) bool {
	norm := normalizeKey(key)
	if _, ok := defaultExact[norm]; ok {
		return true
	}
	for _, extra := range cfg.Extra {
		if norm == normalizeKey(extra) {
			return true
		}
	}
	for _, suf := range defaultSuffixes {
		if norm == suf || strings.HasSuffix(norm, "_"+suf) || strings.HasSuffix(norm, "-"+suf) {
			return true
		}
	}
	for _, re := range cfg.Patterns {
		if re != nil && (re.MatchString(key) || re.MatchString(norm)) {
			return true
		}
	}
	return false
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// CompilePatterns compiles key-name regular expressions. Invalid patterns
// are skipped (the caller should validate if it wants to fail config load).
func CompilePatterns(exprs []string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(exprs))
	for _, expr := range exprs {
		expr = strings.TrimSpace(expr)
		if expr == "" {
			continue
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			continue
		}
		out = append(out, re)
	}
	return out
}

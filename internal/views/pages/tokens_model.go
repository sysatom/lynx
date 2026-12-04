package pages

import (
	"strings"
	"time"
)

// TokenRow is safe API token metadata for display.
type TokenRow struct {
	ID             string
	Name           string
	Note           string
	Scope          string
	AllowedSources []string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

// TokenScopeIsRead reports whether the token is a read-only scoped token.
func TokenScopeIsRead(scope string) bool {
	s := strings.ToLower(strings.TrimSpace(scope))
	return s == "read" || s == "read-only" || s == "readonly"
}

// TokenScopeValue is the stored scope value (ingest or read).
func TokenScopeValue(scope string) string {
	if TokenScopeIsRead(scope) {
		return "read"
	}
	return "ingest"
}

// TokenScopeLabel is the short Tokens table and form label for a scope.
func TokenScopeLabel(scope string) string {
	if TokenScopeIsRead(scope) {
		return "Read-only"
	}
	return "Ingest"
}

// TokenSourcesLabel is the compact allowlist display for the Tokens table.
func TokenSourcesLabel(sources []string) string {
	if len(sources) == 0 {
		return "All sources"
	}
	return strings.Join(sources, ", ")
}

// TokenSourcesAttr serializes an allowlist for a data attribute (no secret).
func TokenSourcesAttr(sources []string) string {
	return strings.Join(sources, "\n")
}

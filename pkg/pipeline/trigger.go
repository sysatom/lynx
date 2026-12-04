package pipeline

import (
	"fmt"
	"strings"

	"github.com/sysatom/lynx/pkg/event"
)

// Matches reports whether typ and severity satisfy the trigger.
// An empty Type matches every event type. An empty Severity matches
// every severity. When both are set, both must match (AND).
func (t Trigger) Matches(typ string, severity event.Severity) bool {
	if t.Type != "" && t.Type != typ {
		return false
	}
	if s := strings.ToLower(strings.TrimSpace(t.Severity)); s != "" && s != string(severity) {
		return false
	}
	return true
}

// Normalize trims Type and lowercases Severity so stored values match
// the Event severity catalog.
func (t *Trigger) Normalize() {
	if t == nil {
		return
	}
	t.Type = strings.TrimSpace(t.Type)
	t.Severity = strings.ToLower(strings.TrimSpace(t.Severity))
}

// KnownSeverity reports whether s is one of the catalog severities.
func KnownSeverity(s string) bool {
	switch event.Severity(s) {
	case event.SeverityInfo, event.SeverityWarning, event.SeverityError, event.SeverityCritical:
		return true
	default:
		return false
	}
}

// ValidateTrigger accepts an empty severity (match all) or one of the
// known catalog values. Unknown values are rejected so a typo cannot
// silently match nothing, or everything.
func ValidateTrigger(t Trigger) error {
	s := strings.ToLower(strings.TrimSpace(t.Severity))
	if s == "" {
		return nil
	}
	if !KnownSeverity(s) {
		return fmt.Errorf("trigger severity %q is not one of info, warning, error, critical", t.Severity)
	}
	return nil
}

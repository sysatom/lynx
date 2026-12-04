package pipeline

import (
	"errors"
	"fmt"
	"strings"
	"time"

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
// MaxCooldownSeconds is the longest allowed trigger cooldown window (7 days).
const MaxCooldownSeconds = 7 * 24 * 60 * 60

func ValidateTrigger(t Trigger) error {
	s := strings.ToLower(strings.TrimSpace(t.Severity))
	if s != "" && !KnownSeverity(s) {
		return fmt.Errorf("trigger severity %q is not one of info, warning, error, critical", t.Severity)
	}
	if t.CooldownSeconds < 0 || t.CooldownSeconds > MaxCooldownSeconds {
		return fmt.Errorf("trigger cooldown must be between 1 and %d seconds", MaxCooldownSeconds)
	}
	if t.CooldownEnabled && t.CooldownSeconds < 1 {
		return errors.New("trigger cooldown is enabled but cooldown_seconds is unset")
	}
	return nil
}

// CooldownWindow is the configured trigger cooldown duration, or 0 when
// cooldown is disabled or the window is invalid.
func (t Trigger) CooldownWindow() time.Duration {
	if !t.CooldownEnabled || t.CooldownSeconds < 1 {
		return 0
	}
	return time.Duration(t.CooldownSeconds) * time.Second
}

// CooldownReason is the recorded run error for a suppressed trigger.
func CooldownReason(last time.Time, window time.Duration) string {
	if last.IsZero() {
		return fmt.Sprintf("cooldown: window %s is still open", window)
	}
	return fmt.Sprintf("cooldown: last trigger at %s (window %s)", last.UTC().Format(time.RFC3339), window)
}

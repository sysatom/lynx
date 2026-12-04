package notify

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// SettingsID is the singleton notify_settings row id.
const SettingsID = "default"

// Hold reasons persisted on notify_holds.
const (
	HoldReasonQuiet = "quiet"
	HoldReasonStorm = "storm"
)

// Settings are delivery rules for external channels.
type Settings struct {
	QuietEnabled   bool
	QuietStart     string // HH:MM in Timezone
	QuietEnd       string // HH:MM in Timezone
	Timezone       string // IANA name
	StormEnabled   bool
	StormWindowSec int
	StormMax       int // max immediate sends per channel+title in the window
}

// DefaultSettings returns the factory defaults when no row is stored.
func DefaultSettings() Settings {
	return Settings{
		QuietEnabled:   false,
		QuietStart:     "22:00",
		QuietEnd:       "07:00",
		Timezone:       "UTC",
		StormEnabled:   true,
		StormWindowSec: 60,
		StormMax:       1,
	}
}

// Normalize fills blanks and clamps invalid numbers.
func (s *Settings) Normalize() {
	if s == nil {
		return
	}
	def := DefaultSettings()
	s.QuietStart = strings.TrimSpace(s.QuietStart)
	s.QuietEnd = strings.TrimSpace(s.QuietEnd)
	s.Timezone = strings.TrimSpace(s.Timezone)
	if s.QuietStart == "" {
		s.QuietStart = def.QuietStart
	}
	if s.QuietEnd == "" {
		s.QuietEnd = def.QuietEnd
	}
	if s.Timezone == "" {
		s.Timezone = def.Timezone
	}
	if s.StormWindowSec <= 0 {
		s.StormWindowSec = def.StormWindowSec
	}
	if s.StormMax <= 0 {
		s.StormMax = def.StormMax
	}
}

// Validate reports whether the settings can be saved.
func (s Settings) Validate() error {
	s.Normalize()
	if _, err := time.LoadLocation(s.Timezone); err != nil {
		return fmt.Errorf("timezone %q is not a valid IANA name", s.Timezone)
	}
	if _, err := parseClock(s.QuietStart); err != nil {
		return fmt.Errorf("quiet_start: %w", err)
	}
	if _, err := parseClock(s.QuietEnd); err != nil {
		return fmt.Errorf("quiet_end: %w", err)
	}
	if s.StormWindowSec > 24*60*60 {
		return errors.New("storm_window_sec must be at most 86400")
	}
	if s.StormMax > 100 {
		return errors.New("storm_max must be at most 100")
	}
	return nil
}

// StormWindow is the storm suppression duration.
func (s Settings) StormWindow() time.Duration {
	s.Normalize()
	return time.Duration(s.StormWindowSec) * time.Second
}

// InQuietHours reports whether t falls inside the configured daily window
// in the settings timezone. An empty or equal start/end is never quiet.
func (s Settings) InQuietHours(t time.Time) bool {
	s.Normalize()
	if !s.QuietEnabled {
		return false
	}
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return false
	}
	startMin, err := parseClock(s.QuietStart)
	if err != nil {
		return false
	}
	endMin, err := parseClock(s.QuietEnd)
	if err != nil {
		return false
	}
	if startMin == endMin {
		return false
	}
	local := t.In(loc)
	nowMin := local.Hour()*60 + local.Minute()
	if startMin < endMin {
		return nowMin >= startMin && nowMin < endMin
	}
	// Window crosses midnight (e.g. 22:00–07:00).
	return nowMin >= startMin || nowMin < endMin
}

func parseClock(v string) (int, error) {
	parts := strings.Split(v, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("want HH:MM, got %q", v)
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil || h < 0 || h > 23 {
		return 0, fmt.Errorf("invalid hour in %q", v)
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid minute in %q", v)
	}
	return h*60 + m, nil
}

// GroupKey builds the storm/digest grouping key for one channel title.
func GroupKey(channelID, title string) string {
	return channelID + "\x1f" + title
}

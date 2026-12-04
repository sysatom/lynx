// Package partials holds shared templ components and view helpers used by Lynx pages.
package partials

import (
	"strconv"
	"time"
)

// IntAttr formats an int for an HTML attribute value.
func IntAttr(n int) string {
	return strconv.Itoa(n)
}

// Int64Attr renders an int64 for an HTML attribute.
func Int64Attr(n int64) string {
	return strconv.FormatInt(n, 10)
}

// BoolAttr renders a bool for an HTML attribute.
func BoolAttr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// PipelineCooldownSecondsAttr is the editor window value; 60 is the

// FormatOccurred formats an event timestamp for list display.
func FormatOccurred(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// FormatDateTime formats a timestamp with seconds for detail display.
func FormatDateTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

// FormatDateTimeClock formats a timestamp with seconds and no zone
// suffix. The browser rewrites it to the local timezone; the zone
// belongs in the column header instead.
func FormatDateTimeClock(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05")
}

// FormatDateTimeMinutes formats a timestamp as YYYY-MM-DD HH:mm in UTC.
// The browser rewrites visible values to the local timezone and omits
// the zone label; the zone belongs in the column header instead.
func FormatDateTimeMinutes(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04")
}

// FormatMonthDay formats a UTC date as MM-DD for chart axis ticks.
func FormatMonthDay(t time.Time) string {
	return t.UTC().Format("01-02")
}

// FormatMonthDayTime formats a UTC timestamp as MM-DD HH:mm for compact
// list cells. The browser rewrites it locally; the full year and zone
// stay in the hover title.
func FormatMonthDayTime(t time.Time) string {
	return t.UTC().Format("01-02 15:04")
}

// FormatDateTimeAttr formats a timestamp for a <time datetime> attribute.
func FormatDateTimeAttr(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func formatOptionalTime(t *time.Time, format func(time.Time) string) string {
	if t == nil {
		return "Never"
	}
	return format(*t)
}

// FormatLastRun formats an optional last-run timestamp.
func FormatLastRun(t *time.Time) string {
	return formatOptionalTime(t, FormatOccurred)
}

// FormatLastUsed formats an optional last-used timestamp.
func FormatLastUsed(t *time.Time) string {
	return formatOptionalTime(t, FormatDateTime)
}

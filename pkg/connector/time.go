package connector

import "time"

// Vendor APIs disagree on timestamp spelling: besides RFC 3339 several
// LAN tools emit space-separated UTC timestamps. Layouts without a zone
// are parsed as UTC by time.Parse, which matches those tools.
var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999Z",
	"2006-01-02 15:04:05Z",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
}

// OccurredOr returns t, or fallback when t is zero (a vendor record
// without a usable timestamp is dated at poll time).
func OccurredOr(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback
	}
	return t
}

// ParseTime returns the first value that parses as a known vendor
// timestamp layout, in UTC.
func ParseTime(values ...string) time.Time {
	for _, v := range values {
		if v == "" {
			continue
		}
		for _, layout := range timeLayouts {
			if t, err := time.Parse(layout, v); err == nil {
				return t.UTC()
			}
		}
	}
	return time.Time{}
}

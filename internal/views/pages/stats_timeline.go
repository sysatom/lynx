package pages

import (
	"fmt"
	"github.com/sysatom/lynx/internal/views/partials"
	"sort"
	"time"
)

// statHour is the canonical rollup key: UTC, truncated to the hour.
// time.Time values must not be used as map keys until their location
// is normalized; Postgres/Ent may return the same instant in Local
// or a fixed zone, which would miss a UTC lookup and flatten the
// timeline to zeros.
func statHour(t time.Time) time.Time {
	return t.UTC().Truncate(time.Hour)
}

func (d StatsPageData) bucketTotals() map[time.Time]int64 {
	byBucket := make(map[time.Time]int64, len(d.Rows))
	for _, r := range d.Rows {
		if r.Bucket.IsZero() {
			continue
		}
		byBucket[statHour(r.Bucket)] += r.Count
	}
	return byBucket
}

func timelineBucketTotal(byBucket map[time.Time]int64, start time.Time, step time.Duration) int64 {
	if step <= time.Hour {
		return byBucket[start]
	}
	var total int64
	end := start.Add(step)
	for hour, count := range byBucket {
		if !hour.Before(start) && hour.Before(end) {
			total += count
		}
	}
	return total
}

// timelineStep is the chart grain: hourly for 24h and 7d, daily for
// 30d (or any window of 14 days or longer) so the CSS bar chart can
// show the whole series without overflowing the card.
func (d StatsPageData) timelineStep(first, last time.Time) time.Duration {
	if d.SelectedRange() == StatsRange30d {
		return 24 * time.Hour
	}
	if !first.IsZero() && last.Sub(first) >= 14*24*time.Hour {
		return 24 * time.Hour
	}
	return time.Hour
}

func (d StatsPageData) chartStep() time.Duration {
	byBucket := d.bucketTotals()
	first, last, ok := d.timelineBounds(byBucket)
	if !ok {
		if d.SelectedRange() == StatsRange30d {
			return 24 * time.Hour
		}
		return time.Hour
	}
	return d.timelineStep(statHour(first), statHour(last))
}

// Timeline returns per-bucket totals in bucket order, summing every
// type, source, and severity recorded for the bucket. Rollup buckets
// are hour-truncated (see pkg/event). Hours (or days, on the 30-day
// range) between the window bounds without any rollup are filled
// with zero-count points so the chart does not compress empty time.
func (d StatsPageData) Timeline() []StatPoint {
	byBucket := d.bucketTotals()
	first, last, ok := d.timelineBounds(byBucket)
	if !ok {
		return nil
	}
	first, last = statHour(first), statHour(last)
	step := d.timelineStep(first, last)
	if step > time.Hour {
		first = first.Truncate(step)
		last = last.Truncate(step)
	}
	if last.Before(first) {
		first, last = last, first
	}
	if last.Equal(first) && d.Since.IsZero() {
		return []StatPoint{{Bucket: first, Count: timelineBucketTotal(byBucket, first, step)}}
	}
	steps := int(last.Sub(first)/step) + 1
	// The panel window is at most the retention window; refuse to
	// synthesize an unbounded axis from out-of-window rows.
	if steps > 24*32 {
		points := make([]StatPoint, 0, len(byBucket))
		for bucket, count := range byBucket {
			points = append(points, StatPoint{Bucket: bucket, Count: count})
		}
		sort.Slice(points, func(i, j int) bool { return points[i].Bucket.Before(points[j].Bucket) })
		return points
	}
	filled := make([]StatPoint, 0, steps)
	for t := first; !t.After(last); t = t.Add(step) {
		filled = append(filled, StatPoint{Bucket: t, Count: timelineBucketTotal(byBucket, t, step)})
	}
	return filled
}

// timelineBounds is the first and last charted hour. When Since and
// Until are set, the axis covers the selected window even if some
// hours have no rollups; otherwise it spans the first and last row.
func (d StatsPageData) timelineBounds(byBucket map[time.Time]int64) (first, last time.Time, ok bool) {
	if !d.Since.IsZero() && !d.Until.IsZero() {
		if len(byBucket) == 0 {
			return time.Time{}, time.Time{}, false
		}
		first = statHour(d.Since)
		last = statHour(d.Until)
		if last.Before(first) {
			first, last = last, first
		}
		return first, last, true
	}
	if len(byBucket) == 0 {
		return time.Time{}, time.Time{}, false
	}
	for bucket := range byBucket {
		if first.IsZero() || bucket.Before(first) {
			first = bucket
		}
		if last.IsZero() || bucket.After(last) {
			last = bucket
		}
	}
	return first, last, true
}

// TimelineMax is the tallest charted bar, used to scale the axis.
func (d StatsPageData) TimelineMax() int64 {
	var tallest int64
	for _, p := range d.Timeline() {
		if p.Count > tallest {
			tallest = p.Count
		}
	}
	return tallest
}

// Peak returns the busiest hourly rollup in the page rows; ties keep
// the earliest hour. This stays hourly even when the chart uses daily
// bars, and is the zero StatPoint when no hour has a positive count.
func (d StatsPageData) Peak() StatPoint {
	var peak StatPoint
	for bucket, count := range d.bucketTotals() {
		if count > peak.Count || (count == peak.Count && count > 0 && bucket.Before(peak.Bucket)) {
			peak = StatPoint{Bucket: bucket, Count: count}
		}
	}
	return peak
}

// HasPeak reports whether Peak refers to a real hour, not the zero time.
func (d StatsPageData) HasPeak() bool {
	peak := d.Peak()
	return peak.Count > 0 && !peak.Bucket.IsZero()
}

// PeakAttr is the datetime attribute for the peak hour, or empty when
// there is no real peak so the client does not localize year 1.
func (d StatsPageData) PeakAttr() string {
	if !d.HasPeak() {
		return ""
	}
	return partials.FormatDateTimeAttr(d.Peak().Bucket)
}

// TimelineIsDense reports whether the chart has too many columns to
// keep the default 3px minimum column width without overflowing.
func (d StatsPageData) TimelineIsDense() bool {
	return d.TimelineBucketCount() > 96
}

// TimelineGranularityLabel describes the chart bucket size.
func (d StatsPageData) TimelineGranularityLabel() string {
	if d.chartStep() > time.Hour {
		return "Daily buckets"
	}
	return "Hourly buckets"
}

// StatBucketRange describes one hourly bucket as a start–end window.
// The fallback is UTC minutes; the browser rewrites tooltips locally.
func StatBucketRange(start time.Time) string {
	return statBucketRange(start, time.Hour)
}

func statBucketRange(start time.Time, step time.Duration) string {
	if step <= 0 {
		step = time.Hour
	}
	end := start.Add(step)
	left := partials.FormatDateTimeMinutes(start)
	right := partials.FormatDateTimeMinutes(end)
	if len(left) >= 16 && len(right) >= 16 && left[:10] == right[:10] {
		return left + "–" + right[11:]
	}
	return left + " – " + right
}

// StatPointTitle returns the tooltip text for one hourly timeline bar.
func StatPointTitle(p StatPoint) string {
	return StatsPageData{}.statPointTitle(p)
}

func (d StatsPageData) statPointTitle(p StatPoint) string {
	noun := "events"
	if p.Count == 1 {
		noun = "event"
	}
	return fmt.Sprintf("%s · %d %s", statBucketRange(p.Bucket, d.chartStep()), p.Count, noun)
}

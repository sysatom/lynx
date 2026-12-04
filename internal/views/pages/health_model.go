package pages

import (
	"time"
)

// HealthErrorRow is one recent error-log entry shown on the health page.
type HealthErrorRow struct {
	Time    time.Time
	Message string
	Caller  string
}

// HealthPageData is the health page model.
type HealthPageData struct {
	CSRFToken     string
	OutboxDepth   int64
	DLQDepth      int64
	RawEvents     int64
	Events        int64
	RecentErrors  []HealthErrorRow
	GeneratedAt   time.Time
	PostgresUp    *bool
	RedisStreamUp *bool
}

// Attention reports whether the Health header should show a quiet
// attention cue (dead letters or recent errors). A non-zero outbox
// depth is queued work, not by itself a problem.
func (d HealthPageData) Attention() bool {
	if d.DLQDepth > 0 || len(d.RecentErrors) > 0 {
		return true
	}
	if d.PostgresUp != nil && !*d.PostgresUp {
		return true
	}
	if d.RedisStreamUp != nil && !*d.RedisStreamUp {
		return true
	}
	return false
}

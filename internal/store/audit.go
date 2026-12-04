package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/auditevent"
)

// AuditResult is the outcome of a recorded action.
const (
	AuditResultSuccess = "success"
	AuditResultFailure = "failure"
)

// AuditEvent is one security-sensitive action for the Audit page.
type AuditEvent struct {
	ID         string
	At         time.Time
	ActorID    string
	Action     string
	TargetType string
	TargetID   string
	TargetName string
	Result     string
	IP         string
	UserAgent  string
	Context    map[string]any
}

// AuditListQuery filters the audit log, newest first.
type AuditListQuery struct {
	Action   string
	Result   string
	CursorAt *time.Time
	CursorID string
	Limit    int
}

// InsertAuditEvent persists one audit row. Context must not contain secrets.
func (s *Store) InsertAuditEvent(ctx context.Context, ev AuditEvent) error {
	if ev.ID == "" {
		ev.ID = uuid.NewString()
	}
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	if ev.Context == nil {
		ev.Context = map[string]any{}
	}
	if ev.UserAgent != "" && len(ev.UserAgent) > 200 {
		ev.UserAgent = ev.UserAgent[:200]
	}
	return s.client.AuditEvent.Create().
		SetID(ev.ID).
		SetAt(ev.At).
		SetActorID(ev.ActorID).
		SetAction(ev.Action).
		SetTargetType(ev.TargetType).
		SetTargetID(ev.TargetID).
		SetTargetName(ev.TargetName).
		SetResult(ev.Result).
		SetIP(ev.IP).
		SetUserAgent(ev.UserAgent).
		SetContext(ev.Context).
		Exec(ctx)
}

// ListAuditEvents returns a page of audit rows, newest first.
func (s *Store) ListAuditEvents(ctx context.Context, q AuditListQuery) ([]AuditEvent, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	query := s.client.AuditEvent.Query()
	if action := strings.TrimSpace(q.Action); action != "" {
		query = query.Where(auditevent.ActionEQ(action))
	}
	if result := strings.TrimSpace(q.Result); result != "" {
		query = query.Where(auditevent.ResultEQ(result))
	}
	if q.CursorAt != nil && q.CursorID != "" {
		query = query.Where(auditevent.Or(
			auditevent.AtLT(*q.CursorAt),
			auditevent.And(auditevent.AtEQ(*q.CursorAt), auditevent.IDLT(q.CursorID)),
		))
	}
	rows, err := query.
		Order(gen.Desc(auditevent.FieldAt), gen.Desc(auditevent.FieldID)).
		Limit(q.Limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AuditEvent, 0, len(rows))
	for _, row := range rows {
		ctxMap := row.Context
		if ctxMap == nil {
			ctxMap = map[string]any{}
		}
		out = append(out, AuditEvent{
			ID: row.ID, At: row.At, ActorID: row.ActorID, Action: row.Action,
			TargetType: row.TargetType, TargetID: row.TargetID, TargetName: row.TargetName,
			Result: row.Result, IP: row.IP, UserAgent: row.UserAgent, Context: ctxMap,
		})
	}
	return out, nil
}

// NormalizeAuditAction trims an action filter. Unknown values are kept so
// a typo simply yields an empty page rather than every row.
func NormalizeAuditAction(v string) string {
	return strings.TrimSpace(v)
}

// NormalizeAuditResult accepts success or failure; anything else means no filter.
func NormalizeAuditResult(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == AuditResultSuccess || v == AuditResultFailure {
		return v
	}
	return ""
}

// DeleteAuditEventsOlderThan implements audit retention.
func (s *Store) DeleteAuditEventsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	n, err := s.client.AuditEvent.Delete().Where(auditevent.AtLT(cutoff)).Exec(ctx)
	return int64(n), err
}

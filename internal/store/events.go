package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/event"
	"github.com/sysatom/lynx/internal/store/ent/gen/eventrollup"
	"github.com/sysatom/lynx/internal/store/ent/gen/ingestheartbeat"
	"github.com/sysatom/lynx/internal/store/ent/gen/predicate"
	"github.com/sysatom/lynx/internal/store/ent/gen/rawevent"
	domevent "github.com/sysatom/lynx/pkg/event"
)

// InsertRawEvent implements domevent.RawEventStore.
func (s *Store) InsertRawEvent(ctx context.Context, re domevent.RawEvent) (domevent.RawEvent, bool, error) {
	results, err := s.InsertRawEventBatch(ctx, []domevent.RawEvent{re})
	if err != nil {
		return domevent.RawEvent{}, false, err
	}
	if len(results) == 0 {
		return domevent.RawEvent{}, false, errors.New("empty batch result")
	}
	return results[0].RawEvent, results[0].Created, nil
}

// InsertRawEventBatch inserts RawEvents and outbox rows in one transaction.
func (s *Store) InsertRawEventBatch(ctx context.Context, events []domevent.RawEvent) ([]domevent.BatchInsertResult, error) {
	var out []domevent.BatchInsertResult
	err := s.withTx(ctx, func(tx *gen.Tx) error {
		local := make([]domevent.BatchInsertResult, 0, len(events))
		for _, re := range events {
			// Ignore() (ON CONFLICT DO UPDATE with each column set to
			// itself) keeps the transaction usable when (source,
			// external_id) already exists; a plain insert would abort it
			// on Postgres and the lookup below could not run, while
			// DO NOTHING would return no row for Ent to scan.
			if err := tx.RawEvent.Create().
				SetID(re.ID).
				SetSource(re.Source).
				SetExternalID(re.ExternalID).
				SetType(re.Type).
				SetPayload(payloadMap(re.Payload)).
				SetTitle(re.Title).
				SetOccurredAt(re.OccurredAt).
				SetReceivedAt(re.ReceivedAt).
				OnConflictColumns(rawevent.FieldSource, rawevent.FieldExternalID).
				Ignore().
				Exec(ctx); err != nil {
				return err
			}
			row, err := tx.RawEvent.Query().
				Where(rawevent.SourceEQ(re.Source), rawevent.ExternalIDEQ(re.ExternalID)).
				Only(ctx)
			if err != nil {
				return err
			}
			if row.ID != re.ID {
				local = append(local, domevent.BatchInsertResult{RawEvent: toDomainRaw(row), Created: false})
				continue
			}
			payload := defMap(toDomainRaw(row))
			if _, oerr := tx.OutboxMessage.Create().
				SetID(uuid.NewString()).
				SetRawEventID(row.ID).
				SetPayload(payload).
				Save(ctx); oerr != nil {
				return oerr
			}
			local = append(local, domevent.BatchInsertResult{RawEvent: toDomainRaw(row), Created: true})
		}
		out = local
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func toDomainRaw(row *gen.RawEvent) domevent.RawEvent {
	return domevent.RawEvent{
		ID: row.ID, Source: row.Source, ExternalID: row.ExternalID, Type: row.Type,
		Payload: payloadRaw(row.Payload), Title: row.Title,
		OccurredAt: row.OccurredAt, ReceivedAt: row.ReceivedAt,
	}
}

// GetRawEvent loads by id.
func (s *Store) GetRawEvent(ctx context.Context, id string) (*domevent.RawEvent, error) {
	row, err := s.client.RawEvent.Get(ctx, id)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	re := toDomainRaw(row)
	return &re, nil
}

// GetRawEvents loads the given ids. Missing rows are omitted.
func (s *Store) GetRawEvents(ctx context.Context, ids []string) (map[string]domevent.RawEvent, error) {
	out := make(map[string]domevent.RawEvent, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}
	rows, err := s.client.RawEvent.Query().Where(rawevent.IDIn(uniq...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = toDomainRaw(row)
	}
	return out, nil
}

// CountRawEvents returns row count.
func (s *Store) CountRawEvents(ctx context.Context) (int64, error) {
	n, err := s.client.RawEvent.Query().Count(ctx)
	return int64(n), err
}

// InsertEvent implements domevent.EventStore.
func (s *Store) InsertEvent(ctx context.Context, ev domevent.Event) error {
	err := s.client.Event.Create().
		SetID(ev.ID).
		SetRawEventID(ev.RawEventID).
		SetType(ev.Type).
		SetSource(ev.Source).
		SetTitle(ev.Title).
		SetSeverity(string(ev.Severity)).
		SetStatus(string(ev.Status)).
		SetUpstreamURL(ev.UpstreamURL).
		SetOccurredAt(ev.OccurredAt).
		SetCreatedAt(ev.CreatedAt).
		SetUpdatedAt(ev.UpdatedAt).
		Exec(ctx)
	if err != nil && gen.IsConstraintError(err) {
		return nil
	}
	return err
}

func toDomainEvent(row *gen.Event) domevent.Event {
	return domevent.Event{
		ID: row.ID, RawEventID: row.RawEventID, Type: row.Type, Source: row.Source,
		Icon: domevent.IconForSource(row.Source), Title: row.Title,
		Severity: domevent.Severity(row.Severity), Status: domevent.EventStatus(row.Status),
		UpstreamURL: row.UpstreamURL,
		OccurredAt:  row.OccurredAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

// GetEvent loads by id.
func (s *Store) GetEvent(ctx context.Context, id string) (*domevent.Event, error) {
	row, err := s.client.Event.Get(ctx, id)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	ev := toDomainEvent(row)
	return &ev, nil
}

// GetEventByRawID loads by raw_event_id.
func (s *Store) GetEventByRawID(ctx context.Context, rawID string) (*domevent.Event, error) {
	row, err := s.client.Event.Query().Where(event.RawEventIDEQ(rawID)).Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	ev := toDomainEvent(row)
	return &ev, nil
}

// GetEventsByRawIDs loads Events keyed by raw_event_id. Missing rows are omitted.
func (s *Store) GetEventsByRawIDs(ctx context.Context, rawIDs []string) (map[string]domevent.Event, error) {
	out := make(map[string]domevent.Event, len(rawIDs))
	if len(rawIDs) == 0 {
		return out, nil
	}
	seen := make(map[string]struct{}, len(rawIDs))
	uniq := make([]string, 0, len(rawIDs))
	for _, id := range rawIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}
	rows, err := s.client.Event.Query().Where(event.RawEventIDIn(uniq...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		ev := toDomainEvent(row)
		out[ev.RawEventID] = ev
	}
	return out, nil
}

func listEventsPredicates(q domevent.ListEventsQuery) []predicate.Event {
	ps := []predicate.Event{
		event.OccurredAtGTE(q.Since),
		event.OccurredAtLTE(q.Until),
	}
	if q.Type != "" {
		ps = append(ps, event.TypeEQ(q.Type))
	}
	if q.Source != "" {
		ps = append(ps, event.SourceEQ(q.Source))
	}
	if q.Severity != "" {
		ps = append(ps, event.SeverityEQ(string(q.Severity)))
	}
	if q.Status != "" {
		ps = append(ps, event.StatusEQ(string(q.Status)))
	}
	if q.Search != "" {
		ps = append(ps, event.Or(
			event.TitleContainsFold(q.Search),
			event.TypeContainsFold(q.Search),
		))
	}
	return ps
}

// ListEvents returns an offset page (newest first).
func (s *Store) ListEvents(ctx context.Context, q domevent.ListEventsQuery) ([]domevent.Event, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	rows, err := s.client.Event.Query().
		Where(listEventsPredicates(q)...).
		Order(gen.Desc(event.FieldOccurredAt), gen.Desc(event.FieldID)).
		Offset(q.Offset).
		Limit(q.Limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domevent.Event, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainEvent(row))
	}
	return out, nil
}

// CountEventsMatching counts the rows matching the query filters.
func (s *Store) CountEventsMatching(ctx context.Context, q domevent.ListEventsQuery) (int64, error) {
	n, err := s.client.Event.Query().Where(listEventsPredicates(q)...).Count(ctx)
	return int64(n), err
}

// ListEventTypes returns the distinct Event types in the window, sorted.
func (s *Store) ListEventTypes(ctx context.Context, since, until time.Time) ([]string, error) {
	var rows []struct {
		Type string `json:"type"`
	}
	err := s.client.Event.Query().
		Where(event.OccurredAtGTE(since), event.OccurredAtLTE(until)).
		GroupBy(event.FieldType).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	types := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Type != "" {
			types = append(types, r.Type)
		}
	}
	slices.Sort(types)
	return types, nil
}

// ListEventSources returns the distinct Event sources in the window, sorted.
func (s *Store) ListEventSources(ctx context.Context, since, until time.Time) ([]string, error) {
	var rows []struct {
		Source string `json:"source"`
	}
	err := s.client.Event.Query().
		Where(event.OccurredAtGTE(since), event.OccurredAtLTE(until)).
		GroupBy(event.FieldSource).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Source != "" {
			sources = append(sources, r.Source)
		}
	}
	slices.Sort(sources)
	return sources, nil
}

// CountEventsGrouped returns filtered-window counts keyed by source or type.
func (s *Store) CountEventsGrouped(ctx context.Context, q domevent.ListEventsQuery, by string) (map[string]int64, error) {
	var field string
	switch by {
	case "source":
		field = event.FieldSource
	case "type":
		field = event.FieldType
	case "severity":
		field = event.FieldSeverity
	default:
		return nil, fmt.Errorf("unsupported event group %q", by)
	}
	var rows []struct {
		Source   string `json:"source"`
		Type     string `json:"type"`
		Severity string `json:"severity"`
		Count    int64  `json:"count"`
	}
	err := s.client.Event.Query().
		Where(listEventsPredicates(q)...).
		GroupBy(field).
		Aggregate(gen.Count()).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		key := r.Source
		switch by {
		case "type":
			key = r.Type
		case "severity":
			key = r.Severity
		}
		out[key] = r.Count
	}
	return out, nil
}

// UpdateEventStatus sets status.
func (s *Store) UpdateEventStatus(ctx context.Context, id string, status domevent.EventStatus) error {
	return s.client.Event.UpdateOneID(id).SetStatus(string(status)).SetUpdatedAt(time.Now().UTC()).Exec(ctx)
}

// CountEvents returns count.
func (s *Store) CountEvents(ctx context.Context) (int64, error) {
	n, err := s.client.Event.Query().Count(ctx)
	return int64(n), err
}

// UpsertRollup implements domevent.StatsStore.
func (s *Store) UpsertRollup(ctx context.Context, bucket time.Time, eventType, source string, severity domevent.Severity, n int64) error {
	err := s.client.EventRollup.Create().
		SetBucket(bucket).
		SetType(eventType).
		SetSource(source).
		SetSeverity(string(severity)).
		SetCount(n).
		OnConflictColumns(eventrollup.FieldBucket, eventrollup.FieldType, eventrollup.FieldSource, eventrollup.FieldSeverity).
		AddCount(n).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("upsert rollup: %w", err)
	}
	return nil
}

// ListRollups returns aggregates.
func (s *Store) ListRollups(ctx context.Context, since, until time.Time) ([]domevent.RollupRow, error) {
	rows, err := s.client.EventRollup.Query().
		Where(eventrollup.BucketGTE(since), eventrollup.BucketLTE(until)).
		Order(eventrollup.ByBucket()).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domevent.RollupRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, domevent.RollupRow{
			Bucket: r.Bucket, Type: r.Type, Source: r.Source,
			Severity: domevent.Severity(r.Severity), Count: r.Count,
		})
	}
	return out, nil
}

// IngestHeartbeatInfo is the last event and process liveness for one source.
type IngestHeartbeatInfo struct {
	Source         string
	LastSeenAt     time.Time
	LastAliveAt    time.Time
	LastExternalID string
}

// ListIngestHeartbeats returns every source that has reported an event
// or process heartbeat, ordered by source.
func (s *Store) ListIngestHeartbeats(ctx context.Context) ([]IngestHeartbeatInfo, error) {
	rows, err := s.client.IngestHeartbeat.Query().Order(ingestheartbeat.ByID()).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]IngestHeartbeatInfo, 0, len(rows))
	for _, r := range rows {
		info := IngestHeartbeatInfo{Source: r.ID, LastSeenAt: r.LastSeenAt, LastExternalID: r.LastExternalID}
		if r.LastAliveAt != nil {
			info.LastAliveAt = *r.LastAliveAt
		}
		out = append(out, info)
	}
	return out, nil
}

// TouchHeartbeat records last event ingest from a source without
// changing process liveness (last_alive_at).
func (s *Store) TouchHeartbeat(ctx context.Context, source, externalID string) error {
	now := time.Now().UTC()
	return s.client.IngestHeartbeat.Create().
		SetID(source).
		SetLastSeenAt(now).
		SetLastExternalID(externalID).
		OnConflictColumns("id").
		Update(func(u *gen.IngestHeartbeatUpsert) {
			u.SetLastSeenAt(now).SetLastExternalID(externalID)
		}).
		Exec(ctx)
}

// TouchAlive records exporter process liveness for a source without
// changing last event fields.
func (s *Store) TouchAlive(ctx context.Context, source string) error {
	now := time.Now().UTC()
	return s.client.IngestHeartbeat.Create().
		SetID(source).
		SetLastAliveAt(now).
		SetLastSeenAt(time.Time{}).
		SetLastExternalID("").
		OnConflictColumns("id").
		Update(func(u *gen.IngestHeartbeatUpsert) {
			u.SetLastAliveAt(now)
		}).
		Exec(ctx)
}

// OutboxRow is an unpublished transactional outbox message.
type OutboxRow struct {
	ID         string
	RawEventID string
	Payload    []byte
}

// outboxClaimStaleAfter reclaims rows left mid-publish after a crash.
const outboxClaimStaleAfter = time.Minute

// ClaimOutboxBatch locks unpublished outbox rows with FOR UPDATE SKIP LOCKED,
// marks them claimed, and returns them for Redis publish. Stale claims older
// than outboxClaimStaleAfter are retried.
func (s *Store) ClaimOutboxBatch(ctx context.Context, limit int) ([]OutboxRow, error) {
	if limit <= 0 {
		limit = 32
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	stale := now.Add(-outboxClaimStaleAfter)
	rows, err := tx.QueryContext(ctx, `
		SELECT id, raw_event_id, payload
		FROM outbox_messages
		WHERE published_at IS NULL
		  AND (claimed_at IS NULL OR claimed_at < $1)
		ORDER BY created_at ASC
		LIMIT $2
		FOR UPDATE SKIP LOCKED
	`, stale, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OutboxRow
	var ids []string
	for rows.Next() {
		var id, rawEventID string
		var payload []byte
		if err := rows.Scan(&id, &rawEventID, &payload); err != nil {
			return nil, err
		}
		ids = append(ids, id)
		out = append(out, OutboxRow{ID: id, RawEventID: rawEventID, Payload: payload})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		const q = `UPDATE outbox_messages SET claimed_at = $1 WHERE id = ANY($2)`
		if _, err := tx.ExecContext(ctx, q, now, ids); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// MarkOutboxPublished stamps published_at.
func (s *Store) MarkOutboxPublished(ctx context.Context, id string) error {
	now := time.Now().UTC()
	return s.client.OutboxMessage.UpdateOneID(id).SetPublishedAt(now).Exec(ctx)
}

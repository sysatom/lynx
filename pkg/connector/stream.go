package connector

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

// IDRecord is one record from a vendor whose native IDs increase
// monotonically, already normalized to its IngestItem.
type IDRecord struct {
	ID   int64
	Item event.IngestItem
}

// TimeRecord is one record from a vendor ordered by creation time,
// already normalized to its IngestItem. Key is the stable native ID,
// used to converge several records sharing one timestamp.
type TimeRecord struct {
	Key        string
	OccurredAt time.Time
	Item       event.IngestItem
}

type idCursor struct {
	LastID      int64 `json:"last_id"`
	Initialized bool  `json:"initialized"`
}

type timeCursor struct {
	Initialized bool      `json:"initialized"`
	LastTime    time.Time `json:"last_time"`
	LastKeys    []string  `json:"last_keys"`
}

// PollIDRecords runs one poll for an ID-watermark connector: the first
// poll establishes a silent baseline at latestID (replaying only the
// backfill window when one is configured), later polls emit every
// record fetchAfter returns above the saved watermark. fetchAfter may
// return records in any order and may include the watermark itself;
// both are normalized here.
func PollIDRecords(ctx context.Context, raw json.RawMessage, backfill time.Duration, fetchAfter func(context.Context, int64) ([]IDRecord, error), latestID func(context.Context) (int64, error)) (Result, error) {
	var cur idCursor
	if err := DecodeCursor(raw, &cur); err != nil {
		return Result{}, err
	}
	now := time.Now().UTC()
	if !cur.Initialized {
		return idBaseline(ctx, backfill, fetchAfter, latestID, now)
	}
	records, err := fetchAfter(ctx, cur.LastID)
	if err != nil {
		return Result{}, err
	}
	sortIDRecords(records)
	var items []event.IngestItem
	for _, r := range records {
		if r.ID > cur.LastID {
			items = append(items, r.Item)
			cur.LastID = r.ID
		}
	}
	next, err := EncodeCursor(cur)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, NextCursor: next}, nil
}

func idBaseline(ctx context.Context, backfill time.Duration, fetchAfter func(context.Context, int64) ([]IDRecord, error), latestID func(context.Context) (int64, error), now time.Time) (Result, error) {
	if backfill <= 0 {
		latest, err := latestID(ctx)
		if err != nil {
			return Result{}, err
		}
		next, err := EncodeCursor(idCursor{LastID: latest, Initialized: true})
		if err != nil {
			return Result{}, err
		}
		// First contact only establishes the baseline; history is not replayed.
		return Result{NextCursor: next}, nil
	}
	records, err := fetchAfter(ctx, 0)
	if err != nil {
		return Result{}, err
	}
	sortIDRecords(records)
	cur := idCursor{Initialized: true}
	cutoff := now.Add(-backfill)
	var items []event.IngestItem
	for _, r := range records {
		if r.ID > cur.LastID {
			cur.LastID = r.ID
		}
		if !occurredOf(r.Item, now).Before(cutoff) {
			items = append(items, r.Item)
		}
	}
	next, err := EncodeCursor(cur)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, NextCursor: next}, nil
}

// PollTimeRecords runs one poll for a time-watermark connector.
// fetchBaseline returns the vendor's latest records (one page is
// enough to establish the watermark); fetchSince returns records back
// to the given time, including records at that exact time, which the
// saved LastKeys set deduplicates so same-timestamp records converge.
// A nil fetchSince reuses fetchBaseline for later polls, for vendors
// whose only listing is a full window the watermark then filters.
func PollTimeRecords(ctx context.Context, raw json.RawMessage, backfill time.Duration, fetchBaseline func(context.Context) ([]TimeRecord, error), fetchSince func(context.Context, time.Time) ([]TimeRecord, error)) (Result, error) {
	var cur timeCursor
	if err := DecodeCursor(raw, &cur); err != nil {
		return Result{}, err
	}
	now := time.Now().UTC()
	if !cur.Initialized {
		return timeBaseline(ctx, backfill, fetchBaseline, fetchSince, now)
	}
	fetch := fetchSince
	if fetch == nil {
		fetch = func(ctx context.Context, _ time.Time) ([]TimeRecord, error) {
			return fetchBaseline(ctx)
		}
	}
	records, err := fetch(ctx, cur.LastTime)
	if err != nil {
		return Result{}, err
	}
	orig := cur
	var items []event.IngestItem
	for _, r := range records {
		if isNewTimeRecord(r, orig) {
			items = append(items, r.Item)
		}
		cur = advanceTimeCursor(cur, r)
	}
	sortItemsByOccurred(items)
	next, err := EncodeCursor(cur)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, NextCursor: next}, nil
}

func timeBaseline(ctx context.Context, backfill time.Duration, fetchBaseline func(context.Context) ([]TimeRecord, error), fetchSince func(context.Context, time.Time) ([]TimeRecord, error), now time.Time) (Result, error) {
	var records []TimeRecord
	var err error
	if backfill > 0 && fetchSince != nil {
		records, err = fetchSince(ctx, now.Add(-backfill))
	} else {
		records, err = fetchBaseline(ctx)
	}
	if err != nil {
		return Result{}, err
	}
	cur := timeCursor{Initialized: true}
	for _, r := range records {
		cur = advanceTimeCursor(cur, r)
	}
	next, err := EncodeCursor(cur)
	if err != nil {
		return Result{}, err
	}
	if backfill <= 0 {
		// First contact only establishes the baseline; history is not replayed.
		return Result{NextCursor: next}, nil
	}
	cutoff := now.Add(-backfill)
	var items []event.IngestItem
	for _, r := range records {
		if !r.OccurredAt.Before(cutoff) {
			items = append(items, r.Item)
		}
	}
	sortItemsByOccurred(items)
	return Result{Items: items, NextCursor: next}, nil
}

// TransitionRecord is one observed state of a vendor entity,
// already fetched by a state-transition connector. Key is the
// entity's stable identity, State its observed state, and Value the
// vendor record the emitter builds an IngestItem from.
type TransitionRecord[S comparable, T any] struct {
	Key   string
	State S
	Value T
}

type transitionCursor[S comparable] struct {
	Initialized bool         `json:"initialized"`
	States      map[string]S `json:"states"`
}

// PollTransitions runs one poll for a state-transition connector:
// fetch returns every entity's current state, emit decides which
// observations are events (returning false records the state
// silently), and the cursor keeps each entity's previous state.
// The first poll passes baseline=true to every emit call; entities
// that disappear are forgotten. An observed state is never an edge
// by itself: emit sees prev and known so it can require an actual
// transition instead of fabricating one for a first sighting.
func PollTransitions[S comparable, T any](ctx context.Context, raw json.RawMessage, fetch func(context.Context) ([]TransitionRecord[S, T], error), emit func(value T, prev S, known bool, baseline bool) (event.IngestItem, bool)) (Result, error) {
	cur := transitionCursor[S]{States: map[string]S{}}
	if err := DecodeCursor(raw, &cur); err != nil {
		return Result{}, err
	}
	if cur.States == nil {
		cur.States = map[string]S{}
	}
	records, err := fetch(ctx)
	if err != nil {
		return Result{}, err
	}
	baseline := !cur.Initialized
	seen := make(map[string]bool, len(records))
	var items []event.IngestItem
	for _, r := range records {
		if r.Key == "" {
			continue
		}
		seen[r.Key] = true
		prev, known := cur.States[r.Key]
		if item, ok := emit(r.Value, prev, known, baseline); ok {
			items = append(items, item)
		}
		cur.States[r.Key] = r.State
	}
	for key := range cur.States {
		if !seen[key] {
			delete(cur.States, key)
		}
	}
	cur.Initialized = true
	next, err := EncodeCursor(cur)
	if err != nil {
		return Result{}, err
	}
	return Result{Items: items, NextCursor: next}, nil
}

func isNewTimeRecord(r TimeRecord, cur timeCursor) bool {
	if r.OccurredAt.After(cur.LastTime) {
		return true
	}
	if !r.OccurredAt.Equal(cur.LastTime) || r.Key == "" {
		return false
	}
	return !slices.Contains(cur.LastKeys, r.Key)
}

func advanceTimeCursor(cur timeCursor, r TimeRecord) timeCursor {
	switch {
	case r.OccurredAt.After(cur.LastTime):
		cur.LastTime = r.OccurredAt
		cur.LastKeys = []string{r.Key}
	case r.OccurredAt.Equal(cur.LastTime):
		if r.Key != "" && !slices.Contains(cur.LastKeys, r.Key) {
			cur.LastKeys = append(cur.LastKeys, r.Key)
		}
	}
	return cur
}

func occurredOf(item event.IngestItem, fallback time.Time) time.Time {
	if item.OccurredAt != nil && !item.OccurredAt.IsZero() {
		return *item.OccurredAt
	}
	return fallback
}

func sortIDRecords(records []IDRecord) {
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
}

func sortItemsByOccurred(items []event.IngestItem) {
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i].OccurredAt, items[j].OccurredAt
		if a == nil || b == nil {
			return items[i].ExternalID < items[j].ExternalID
		}
		if !a.Equal(*b) {
			return a.Before(*b)
		}
		return items[i].ExternalID < items[j].ExternalID
	})
}

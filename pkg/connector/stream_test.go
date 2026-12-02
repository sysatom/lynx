package connector

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

func idItem(occurred time.Time) event.IngestItem {
	return event.IngestItem{Source: "test", ExternalID: "r", Type: "test.record.created", OccurredAt: &occurred}
}

func TestPollIDRecords_BaselineSilentThenNew(t *testing.T) {
	now := time.Now().UTC()
	records := []IDRecord{{ID: 1, Item: idItem(now)}, {ID: 2, Item: idItem(now)}}
	fetch := func(context.Context, int64) ([]IDRecord, error) { return records, nil }
	latest := func(context.Context) (int64, error) { return 2, nil }

	baseline, err := PollIDRecords(context.Background(), nil, 0, fetch, latest)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	records = append(records, IDRecord{ID: 3, Item: idItem(now)})
	next, err := PollIDRecords(context.Background(), baseline.NextCursor, 0, fetch, latest)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)

	again, err := PollIDRecords(context.Background(), next.NextCursor, 0, fetch, latest)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestPollIDRecords_BackfillEmitsOnlyRecent(t *testing.T) {
	now := time.Now().UTC()
	records := []IDRecord{
		{ID: 1, Item: idItem(now.Add(-72 * time.Hour))},
		{ID: 2, Item: idItem(now.Add(-time.Hour))},
	}
	fetch := func(context.Context, int64) ([]IDRecord, error) { return records, nil }
	latest := func(context.Context) (int64, error) { return 2, nil }

	first, err := PollIDRecords(context.Background(), nil, 24*time.Hour, fetch, latest)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
}

func TestPollTimeRecords_SameTimestampConverges(t *testing.T) {
	ts := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	mk := func(key string) TimeRecord {
		return TimeRecord{Key: key, OccurredAt: ts, Item: event.IngestItem{Source: "test", ExternalID: key, Type: "test.record.created", OccurredAt: &ts}}
	}
	records := []TimeRecord{mk("a")}
	baselineFetch := func(context.Context) ([]TimeRecord, error) { return records, nil }
	sinceFetch := func(context.Context, time.Time) ([]TimeRecord, error) { return records, nil }

	baseline, err := PollTimeRecords(context.Background(), nil, 0, baselineFetch, sinceFetch)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	records = []TimeRecord{mk("a"), mk("b")}
	next, err := PollTimeRecords(context.Background(), baseline.NextCursor, 0, baselineFetch, sinceFetch)
	require.NoError(t, err)
	require.Len(t, next.Items, 1, "only the unseen record at the shared timestamp is emitted")
	require.Equal(t, "b", next.Items[0].ExternalID)

	again, err := PollTimeRecords(context.Background(), next.NextCursor, 0, baselineFetch, sinceFetch)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestPollTransitions_BaselineSilentThenOnlyObservedEdges(t *testing.T) {
	type entity struct {
		Name   string
		Status string
	}
	rec := func(name, status string) TransitionRecord[string, entity] {
		return TransitionRecord[string, entity]{Key: name, State: status, Value: entity{Name: name, Status: status}}
	}
	records := []TransitionRecord[string, entity]{rec("a", "up")}
	fetch := func(context.Context) ([]TransitionRecord[string, entity], error) { return records, nil }
	emit := func(e entity, prev string, known bool, baseline bool) (event.IngestItem, bool) {
		if baseline || !known {
			return event.IngestItem{}, false
		}
		if e.Status == "down" && prev != "down" {
			return event.IngestItem{Source: "test", ExternalID: e.Name + ":down", Type: "test.monitor.went_down"}, true
		}
		return event.IngestItem{}, false
	}

	baseline, err := PollTransitions(context.Background(), nil, fetch, emit)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	// A first-seen entity in the down state is recorded, not reported:
	// no edge was observed for it.
	records = []TransitionRecord[string, entity]{rec("a", "up"), rec("b", "down")}
	firstSeen, err := PollTransitions(context.Background(), baseline.NextCursor, fetch, emit)
	require.NoError(t, err)
	require.Empty(t, firstSeen.Items)

	records = []TransitionRecord[string, entity]{rec("a", "down"), rec("b", "down")}
	edged, err := PollTransitions(context.Background(), firstSeen.NextCursor, fetch, emit)
	require.NoError(t, err)
	require.Len(t, edged.Items, 1)
	require.Equal(t, "a:down", edged.Items[0].ExternalID)
}

func TestPollTimeRecords_NilFetchSinceReusesBaselineFetch(t *testing.T) {
	ts := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	mk := func(key string) TimeRecord {
		return TimeRecord{Key: key, OccurredAt: ts, Item: event.IngestItem{Source: "test", ExternalID: key, Type: "test.record.created", OccurredAt: &ts}}
	}
	records := []TimeRecord{mk("a")}
	fetch := func(context.Context) ([]TimeRecord, error) { return records, nil }

	baseline, err := PollTimeRecords(context.Background(), nil, 0, fetch, nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	records = []TimeRecord{mk("a"), mk("b")}
	next, err := PollTimeRecords(context.Background(), baseline.NextCursor, 0, fetch, nil)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, "b", next.Items[0].ExternalID)
}

func TestPollIDRecords_FetchErrorPropagates(t *testing.T) {
	fetch := func(context.Context, int64) ([]IDRecord, error) { return nil, errors.New("boom") }
	latest := func(context.Context) (int64, error) { return 0, nil }
	_, err := PollIDRecords(context.Background(), []byte(`{"last_id":1,"initialized":true}`), 0, fetch, latest)
	require.ErrorContains(t, err, "boom")
}

func TestParseTime_VendorLayouts(t *testing.T) {
	require.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), ParseTime("2026-12-01T10:00:00Z"))
	require.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), ParseTime("2026-12-01 10:00:00"))
	require.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 500000000, time.UTC), ParseTime("2026-12-01 10:00:00.500Z"))
	require.True(t, ParseTime("not-a-time").IsZero())
}

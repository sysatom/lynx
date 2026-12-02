package specs

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type healthJSON struct {
	RawEvents int64 `json:"raw_events"`
	Events    int64 `json:"events"`
}

func (e *bddEnv) health(t *testing.T) healthJSON {
	t.Helper()
	status, body := e.do(t, nil, http.MethodGet, "/healthz", "", "", nil)
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var out healthJSON
	unmarshal(t, body, &out)
	return out
}

// TestIngest_ProjectsEvent_Behavior verifies the ingest -> Event path:
// a token-authenticated batch persists RawEvents, the asynchronous outbox
// worker projects each new RawEvent to a 1:1 Event, and re-ingesting the
// same (source, external_id) is idempotent.
func TestIngest_ProjectsEvent_Behavior(t *testing.T) {
	e := requireBDD(t)
	sess := e.login(t)
	before := e.health(t)

	suffix := uniqueSuffix()
	source := "bdd-" + suffix
	eventType := "bdd.projection." + suffix
	title := "BDD projection " + suffix

	// Ingest requires a valid bearer token.
	status, _ := e.do(t, nil, http.MethodPost, "/api/v1/ingest/events", "", "",
		marshal(t, map[string]any{"events": []map[string]any{ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello"})}}))
	require.Equal(t, http.StatusUnauthorized, status)
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/ingest/events", "not-a-real-token", "",
		marshal(t, map[string]any{"events": []map[string]any{ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello"})}}))
	require.Equal(t, http.StatusUnauthorized, status)

	// Malformed and invalid batches are rejected before anything persists.
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "", []byte(`{"events": [`))
	require.Equal(t, http.StatusBadRequest, status)
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "",
		marshal(t, map[string]any{"events": []map[string]any{}}))
	require.Equal(t, http.StatusBadRequest, status)
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "",
		marshal(t, map[string]any{"events": []map[string]any{ingestItem(source, "", eventType, title, map[string]any{})}}))
	require.Equal(t, http.StatusBadRequest, status, "missing external_id must be rejected")

	// A two-item batch: one with an explicit title, one relying on the
	// Catalog default for demo.ping.
	results := e.ingest(t, []map[string]any{
		ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello", "marker": suffix}),
		ingestItem(source, "ext-2", "demo.ping", "", map[string]any{}),
	})
	require.True(t, results[0].Created)
	require.True(t, results[1].Created)
	require.NotEmpty(t, results[0].RawEventID)
	require.NotEmpty(t, results[1].RawEventID)
	require.NotEqual(t, results[0].RawEventID, results[1].RawEventID)

	// Re-ingesting the same (source, external_id) returns the original
	// RawEvent without creating a duplicate.
	duplicate := e.ingest(t, []map[string]any{
		ingestItem(source, "ext-1", eventType, title, map[string]any{"message": "hello", "marker": suffix}),
	})
	require.False(t, duplicate[0].Created)
	require.Equal(t, results[0].RawEventID, duplicate[0].RawEventID)
	require.Equal(t, before.RawEvents+2, e.health(t).RawEvents,
		"exactly the two unique RawEvents persist; the duplicate adds none")

	// The outbox worker projects each RawEvent to an Event asynchronously.
	var projected, catalogued EventJSON
	require.Eventually(t, func() bool {
		var ok bool
		projected, ok = e.findEvent(sess.client, results[0].RawEventID)
		return ok
	}, 15*time.Second, 200*time.Millisecond, "ingested RawEvent is projected to an Event")
	require.Equal(t, eventType, projected.Type)
	require.Equal(t, title, projected.Title, "explicit ingest title wins over the Catalog template")
	require.Equal(t, "info", projected.Severity)
	require.Equal(t, "unread", projected.Status)

	require.Eventually(t, func() bool {
		var ok bool
		catalogued, ok = e.findEvent(sess.client, results[1].RawEventID)
		return ok
	}, 15*time.Second, 200*time.Millisecond, "catalogued RawEvent is projected to an Event")
	require.Equal(t, "demo.ping", catalogued.Type)
	require.Equal(t, "Ping", catalogued.Title, "Catalog title template applies when ingest sends no title")

	// Projection stays 1:1 even though ext-1 was ingested twice, and the
	// projected Events are counted by /healthz.
	require.Eventually(t, func() bool {
		events, err := e.listEvents(sess.client)
		if err != nil {
			return false
		}
		count := 0
		for _, ev := range events {
			if ev.RawEventID == results[0].RawEventID {
				count++
			}
		}
		return count == 1 && e.health(t).Events >= before.Events+2
	}, 15*time.Second, 200*time.Millisecond, "exactly one Event per RawEvent, counted by /healthz")
}

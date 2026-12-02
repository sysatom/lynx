package specs

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestMCP_IngestTokenTools_Behavior verifies the MCP surface accepts the
// ingest bearer token (no browser session): tools are listed, list_events
// returns projected Events, an unknown RawEvent id is a 404, and
// trigger_pipeline re-runs matching pipelines for a stored RawEvent.
func TestMCP_IngestTokenTools_Behavior(t *testing.T) {
	e := requireBDD(t)
	sess := e.login(t)

	// MCP requires the ingest token or a session.
	status, _ := e.do(t, nil, http.MethodGet, "/mcp", "", "", nil)
	require.Equal(t, http.StatusUnauthorized, status)

	status, body := e.do(t, nil, http.MethodGet, "/mcp", e.ingestToken, "", nil)
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var listing struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	unmarshal(t, body, &listing)
	names := make([]string, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		names = append(names, tool.Name)
	}
	require.Contains(t, names, "list_events")
	require.Contains(t, names, "list_pipelines")
	require.Contains(t, names, "trigger_pipeline")

	call := func(t *testing.T, tool string, args map[string]any) (int, []byte) {
		t.Helper()
		params := map[string]any{"name": tool}
		if args != nil {
			params["arguments"] = args
		}
		return e.do(t, nil, http.MethodPost, "/mcp", e.ingestToken, "",
			marshal(t, map[string]any{"method": "tools/call", "params": params}))
	}

	// Unknown methods and tools are rejected.
	status, _ = e.do(t, nil, http.MethodPost, "/mcp", e.ingestToken, "",
		marshal(t, map[string]any{"method": "tools/nope", "params": map[string]any{}}))
	require.Equal(t, http.StatusBadRequest, status)
	status, _ = call(t, "nope", nil)
	require.Equal(t, http.StatusBadRequest, status)

	// A notify pipeline plus one ingested RawEvent: the worker delivers
	// the first notification, then an MCP trigger delivers a second.
	suffix := uniqueSuffix()
	eventType := "bdd.mcp." + suffix
	title := "BDD mcp " + suffix
	status, body = e.savePipeline(t, sess, map[string]any{
		"name":    "bdd-mcp-" + suffix,
		"enabled": true,
		"trigger": map[string]any{"type": eventType},
		"steps": []map[string]any{
			{
				"name":   "notify",
				"action": "notify",
				"config": map[string]any{"title": title, "body": "marker={{ .payload.marker }}"},
			},
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))

	results := e.ingest(t, []map[string]any{
		ingestItem("bdd-mcp-"+suffix, "ext-1", eventType, "", map[string]any{"marker": suffix}),
	})
	rawID := results[0].RawEventID
	require.Eventually(t, func() bool {
		return e.countNotifications(sess.client, title) == 1
	}, 15*time.Second, 200*time.Millisecond, "worker runs the pipeline for the ingested RawEvent")

	// list_events over MCP sees the projected Event.
	require.Eventually(t, func() bool {
		callStatus, callBody := call(t, "list_events", nil)
		if callStatus != http.StatusOK {
			return false
		}
		var out struct {
			Content []EventJSON `json:"content"`
		}
		if err := sonicUnmarshal(callBody, &out); err != nil {
			return false
		}
		for _, ev := range out.Content {
			if ev.RawEventID == rawID {
				return true
			}
		}
		return false
	}, 15*time.Second, 200*time.Millisecond, "MCP list_events returns the projected Event")

	// trigger_pipeline validates the RawEvent id, then re-runs pipelines.
	status, _ = call(t, "trigger_pipeline", map[string]any{"raw_event_id": "no-such-raw-event"})
	require.Equal(t, http.StatusNotFound, status)
	status, body = call(t, "trigger_pipeline", map[string]any{"raw_event_id": rawID})
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var triggered struct {
		OK         bool             `json:"ok"`
		RawEventID string           `json:"raw_event_id"`
		Failed     []map[string]any `json:"failed"`
	}
	unmarshal(t, body, &triggered)
	require.True(t, triggered.OK)
	require.Equal(t, rawID, triggered.RawEventID)
	require.Empty(t, triggered.Failed)

	require.Eventually(t, func() bool {
		return e.countNotifications(sess.client, title) == 2
	}, 15*time.Second, 200*time.Millisecond, "MCP trigger re-runs the notify pipeline")
}

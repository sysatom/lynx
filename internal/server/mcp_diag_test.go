package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/pipeline"
)

func TestMCPClampLimit(t *testing.T) {
	require.Equal(t, 20, mcpClampLimit(0))
	require.Equal(t, 20, mcpClampLimit(-1))
	require.Equal(t, 1, mcpClampLimit(1))
	require.Equal(t, 50, mcpClampLimit(50))
	require.Equal(t, 50, mcpClampLimit(500))
}

func TestParseMCPGetEventArgs(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantID  string
		wantRaw string
		wantErr string
	}{
		{name: "requires an id", raw: `{}`, wantErr: "id or raw_event_id required"},
		{name: "accepts id", raw: `{"id":"ev1"}`, wantID: "ev1"},
		{name: "accepts event_id alias", raw: `{"event_id":"ev1"}`, wantID: "ev1"},
		{name: "accepts raw_event_id", raw: `{"raw_event_id":"re1"}`, wantRaw: "re1"},
		{name: "accepts both", raw: `{"id":"ev1","raw_event_id":"re1"}`, wantID: "ev1", wantRaw: "re1"},
		{name: "id wins over event_id", raw: `{"id":"ev1","event_id":"other"}`, wantID: "ev1"},
		{name: "invalid json", raw: `"nope"`, wantErr: "arguments must be a JSON object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, rawID, errMsg := parseMCPGetEventArgs([]byte(tc.raw))
			require.Equal(t, tc.wantErr, errMsg)
			require.Equal(t, tc.wantID, id)
			require.Equal(t, tc.wantRaw, rawID)
		})
	}
}

func TestParseMCPListPipelineRunsArgs(t *testing.T) {
	q, errMsg := parseMCPListPipelineRunsArgs([]byte(`{}`))
	require.Empty(t, errMsg)
	require.Empty(t, q.Name)
	require.Empty(t, q.Status)
	require.Equal(t, 20, q.Limit)
	require.Nil(t, q.CursorTime)
	require.Empty(t, q.CursorID)

	q, errMsg = parseMCPListPipelineRunsArgs([]byte(`{"pipeline":"alpha","status":"suppressed","limit":3}`))
	require.Empty(t, errMsg)
	require.Equal(t, "alpha", q.Name)
	require.Equal(t, pipeline.RunStatusSuppressed, q.Status)
	require.Equal(t, 3, q.Limit)

	_, errMsg = parseMCPListPipelineRunsArgs([]byte(`{"status":"success"}`))
	require.Equal(t, "status must be ok, failed, stopped, or suppressed", errMsg)

	_, errMsg = parseMCPListPipelineRunsArgs([]byte(`{"cursor_id":"r1"}`))
	require.Equal(t, "cursor_id and cursor_created_at are required together", errMsg)

	q, errMsg = parseMCPListPipelineRunsArgs([]byte(`{"cursor_id":"r1","cursor_created_at":"2026-12-04T08:00:00.123456789Z"}`))
	require.Empty(t, errMsg)
	require.Equal(t, "r1", q.CursorID)
	require.NotNil(t, q.CursorTime)
	require.True(t, q.CursorTime.Equal(time.Date(2026, 12, 4, 8, 0, 0, 123456789, time.UTC)))

	_, errMsg = parseMCPListPipelineRunsArgs([]byte(`{"cursor_id":"r1","cursor_created_at":"not-a-time"}`))
	require.Equal(t, "cursor_created_at must be RFC3339", errMsg)

	_, errMsg = parseMCPListPipelineRunsArgs([]byte(`"nope"`))
	require.Equal(t, "arguments must be a JSON object", errMsg)
}

func TestParseMCPListDLQArgs(t *testing.T) {
	name, cursor, limit, errMsg := parseMCPListDLQArgs([]byte(`{}`))
	require.Empty(t, errMsg)
	require.Empty(t, name)
	require.Empty(t, cursor)
	require.Equal(t, 20, limit)

	name, cursor, limit, errMsg = parseMCPListDLQArgs([]byte(`{"name":"alpha","before_id":"1-0","limit":9}`))
	require.Empty(t, errMsg)
	require.Equal(t, "alpha", name)
	require.Equal(t, "1-0", cursor)
	require.Equal(t, 9, limit)

	_, cursor, _, errMsg = parseMCPListDLQArgs([]byte(`{"cursor":"2-0","before_id":"1-0"}`))
	require.Empty(t, errMsg)
	require.Equal(t, "2-0", cursor)

	_, _, _, errMsg = parseMCPListDLQArgs([]byte(`"nope"`))
	require.Equal(t, "arguments must be a JSON object", errMsg)
}

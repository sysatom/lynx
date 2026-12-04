package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/pipeline"
)

func TestParseMCPSummarizeEventsArgs(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	q, errMsg := parseMCPSummarizeEventsArgs([]byte(`{}`), now)
	require.Empty(t, errMsg)
	require.True(t, q.Until.Equal(now))
	require.True(t, q.Since.Equal(now.Add(-24*time.Hour)))

	q, errMsg = parseMCPSummarizeEventsArgs([]byte(`{"since":"2026-12-03T00:00:00Z","until":"2026-12-04T00:00:00Z"}`), now)
	require.Empty(t, errMsg)
	require.True(t, q.Since.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)))
	require.True(t, q.Until.Equal(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)))

	_, errMsg = parseMCPSummarizeEventsArgs([]byte(`{"since":"2026-11-01T00:00:00Z","until":"2026-12-04T00:00:00Z"}`), now)
	require.Equal(t, "window must be at most 7 days", errMsg)

	_, errMsg = parseMCPSummarizeEventsArgs([]byte(`{"since":"2026-12-04T00:00:00Z","until":"2026-12-03T00:00:00Z"}`), now)
	require.Equal(t, "since must be before until", errMsg)

	_, errMsg = parseMCPSummarizeEventsArgs([]byte(`{"since":"nope"}`), now)
	require.Equal(t, "since must be RFC3339", errMsg)

	_, errMsg = parseMCPSummarizeEventsArgs([]byte(`"nope"`), now)
	require.Equal(t, "arguments must be a JSON object", errMsg)
}

func TestRankCountGroups(t *testing.T) {
	rows, truncated := rankCountGroups(map[string]int64{"b": 1, "a": 3, "c": 3}, 2)
	require.True(t, truncated)
	require.Equal(t, "a", rows[0]["key"])
	require.Equal(t, int64(3), rows[0]["count"])
	require.Equal(t, "c", rows[1]["key"])
}

func TestParseMCPDryRunPipelineArgs(t *testing.T) {
	name, rawID, mode, idx, errMsg := parseMCPDryRunPipelineArgs([]byte(`{}`))
	require.Equal(t, "name required", errMsg)
	require.Empty(t, name)
	require.Empty(t, rawID)
	require.Empty(t, mode)
	require.Zero(t, idx)

	name, rawID, mode, idx, errMsg = parseMCPDryRunPipelineArgs([]byte(`{"pipeline":"alpha","raw_event_id":"re1","mode":"only","step_index":2}`))
	require.Empty(t, errMsg)
	require.Equal(t, "alpha", name)
	require.Equal(t, "re1", rawID)
	require.Equal(t, pipeline.TryModeOnly, pipeline.NormalizeTryMode(mode))
	require.Equal(t, 2, idx)

	_, _, _, _, errMsg = parseMCPDryRunPipelineArgs([]byte(`{"name":"alpha"}`))
	require.Equal(t, "raw_event_id required", errMsg)

	_, _, _, _, errMsg = parseMCPDryRunPipelineArgs([]byte(`"nope"`))
	require.Equal(t, "arguments must be a JSON object", errMsg)
}

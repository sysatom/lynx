package store

import (
	"testing"

	"github.com/stretchr/testify/require"
	domevent "github.com/sysatom/lynx/pkg/event"
)

func TestNormalizeAuditFilters(t *testing.T) {
	require.Equal(t, "login", NormalizeAuditAction("  login  "))
	require.Empty(t, NormalizeAuditAction(" \t "))
	require.Equal(t, AuditResultSuccess, NormalizeAuditResult("SUCCESS"))
	require.Equal(t, AuditResultFailure, NormalizeAuditResult(" failure "))
	require.Empty(t, NormalizeAuditResult("ok"))
	require.Empty(t, NormalizeAuditResult(""))
}

func TestWriteResultsMapsRoundTrip(t *testing.T) {
	in := []domevent.WriteResult{
		{RawEventID: "re-1", Created: true},
		{RawEventID: "re-2", Created: false},
	}
	maps := writeResultsToMaps(in)
	require.Equal(t, "re-1", maps[0]["raw_event_id"])
	require.Equal(t, true, maps[0]["created"])
	out := mapsToWriteResults(maps)
	require.Equal(t, in, out)

	// Non-bool created and missing id are ignored rather than panicking.
	partial := mapsToWriteResults([]map[string]any{
		{"raw_event_id": 1, "created": "yes"},
		{"raw_event_id": "re-3", "created": true},
	})
	require.Empty(t, partial[0].RawEventID)
	require.False(t, partial[0].Created)
	require.Equal(t, "re-3", partial[1].RawEventID)
	require.True(t, partial[1].Created)
}

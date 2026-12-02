package server

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGitHubWebhookEvent_MapsDeliveries_Behavior(t *testing.T) {
	cases := []struct {
		name      string
		eventName string
		payload   map[string]any
		wantType  string
		wantExt   string
		wantTitle string
		wantOK    bool
	}{
		{
			name:      "issue opened",
			eventName: "issues",
			payload:   map[string]any{"action": "opened", "issue": map[string]any{"id": float64(42), "title": "Bug"}},
			wantType:  "github.issue.opened", wantExt: "issue:42:opened", wantTitle: "Bug", wantOK: true,
		},
		{
			name:      "issue closed",
			eventName: "issues",
			payload:   map[string]any{"action": "closed", "issue": map[string]any{"id": float64(42), "title": "Bug"}},
			wantType:  "github.issue.closed", wantExt: "issue:42:closed", wantTitle: "Bug", wantOK: true,
		},
		{
			name:      "unmapped issue action is acknowledged only",
			eventName: "issues",
			payload:   map[string]any{"action": "labeled", "issue": map[string]any{"id": float64(42)}},
			wantOK:    false,
		},
		{
			name:      "push",
			eventName: "push",
			payload:   map[string]any{"repository": map[string]any{"id": float64(7)}, "after": "deadbeef", "ref": "refs/heads/main"},
			wantType:  "github.repo.pushed", wantExt: "push:7:deadbeef", wantTitle: "Push to refs/heads/main", wantOK: true,
		},
		{
			name:      "unmapped event type is acknowledged only",
			eventName: "ping",
			payload:   map[string]any{},
			wantOK:    false,
		},
		{
			name:      "push without repository id is not ingested",
			eventName: "push",
			payload:   map[string]any{"after": "deadbeef"},
			wantOK:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			typ, ext, title, ok := githubWebhookEvent(tc.eventName, tc.payload)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantType, typ)
			require.Equal(t, tc.wantExt, ext)
			require.Equal(t, tc.wantTitle, title)
		})
	}
}

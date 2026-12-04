package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func slackEnvelope(eventID string, event map[string]any) map[string]any {
	return map[string]any{
		"type":       "event_callback",
		"event_id":   eventID,
		"event_time": float64(1360782804),
		"team_id":    "T123",
		"event":      event,
	}
}

func TestSlackMapEvent_MapsCommonEvents(t *testing.T) {
	cases := []struct {
		name      string
		envelope  map[string]any
		wantType  string
		wantExt   string
		wantTitle string
		wantOK    bool
	}{
		{
			name: "app mention",
			envelope: slackEnvelope("EvMention", map[string]any{
				"type": "app_mention", "channel": "C123", "user": "U1",
				"text": "<@UBOT> hello", "ts": "1360782804.083113",
			}),
			wantType: "slack.app.mentioned", wantExt: "EvMention",
			wantTitle: "Mentioned in C123: <@UBOT> hello", wantOK: true,
		},
		{
			name: "message posted",
			envelope: slackEnvelope("EvMsg", map[string]any{
				"type": "message", "channel": "C123", "user": "U1",
				"text": "hello world", "ts": "1360782804.083113",
			}),
			wantType: "slack.message.posted", wantExt: "EvMsg",
			wantTitle: "Message in C123: hello world", wantOK: true,
		},
		{
			name: "file share is ingested",
			envelope: slackEnvelope("EvFile", map[string]any{
				"type": "message", "subtype": "file_share", "channel": "C123",
				"user": "U1", "text": "uploaded a file", "ts": "1360782804.083113",
			}),
			wantType: "slack.message.posted", wantExt: "EvFile",
			wantTitle: "Message in C123: uploaded a file", wantOK: true,
		},
		{
			name: "bot message ignored",
			envelope: slackEnvelope("EvBot", map[string]any{
				"type": "message", "subtype": "bot_message", "channel": "C123",
				"text": "echo", "ts": "1360782804.083113",
			}),
		},
		{
			name: "bot_id echo ignored",
			envelope: slackEnvelope("EvBotID", map[string]any{
				"type": "message", "channel": "C123", "bot_id": "B123",
				"text": "echo", "ts": "1360782804.083113",
			}),
		},
		{
			name: "message_changed ignored",
			envelope: slackEnvelope("EvEdit", map[string]any{
				"type": "message", "subtype": "message_changed", "channel": "C123",
				"ts": "1360782804.083113",
			}),
		},
		{
			name: "reaction added",
			envelope: slackEnvelope("EvReact", map[string]any{
				"type": "reaction_added", "user": "U1", "reaction": "thumbsup",
				"item":     map[string]any{"type": "message", "channel": "C123", "ts": "1360782400.498405"},
				"event_ts": "1360782804.083113",
			}),
			wantType: "slack.reaction.added", wantExt: "EvReact",
			wantTitle: ":thumbsup: added in C123", wantOK: true,
		},
		{
			name: "reaction removed",
			envelope: slackEnvelope("EvUnreact", map[string]any{
				"type": "reaction_removed", "user": "U1", "reaction": "thumbsup",
				"item": map[string]any{"type": "message", "channel": "C123", "ts": "1360782400.498405"},
			}),
			wantType: "slack.reaction.removed", wantExt: "EvUnreact",
			wantTitle: ":thumbsup: removed in C123", wantOK: true,
		},
		{
			name: "channel created",
			envelope: slackEnvelope("EvChan", map[string]any{
				"type":    "channel_created",
				"channel": map[string]any{"id": "C024BE91L", "name": "fun", "created": float64(1360782804)},
			}),
			wantType: "slack.channel.created", wantExt: "EvChan",
			wantTitle: "Channel #fun created", wantOK: true,
		},
		{
			name: "channel archived",
			envelope: slackEnvelope("EvArch", map[string]any{
				"type": "channel_archive", "channel": "C024BE91L", "user": "U1",
			}),
			wantType: "slack.channel.archived", wantExt: "EvArch",
			wantTitle: "Channel C024BE91L archived", wantOK: true,
		},
		{
			name: "channel unarchived",
			envelope: slackEnvelope("EvUnarch", map[string]any{
				"type": "channel_unarchive", "channel": "C024BE91L",
			}),
			wantType: "slack.channel.unarchived", wantExt: "EvUnarch",
			wantTitle: "Channel C024BE91L unarchived", wantOK: true,
		},
		{
			name: "channel renamed",
			envelope: slackEnvelope("EvRename", map[string]any{
				"type":    "channel_rename",
				"channel": map[string]any{"id": "C123", "name": "new-name"},
			}),
			wantType: "slack.channel.renamed", wantExt: "EvRename",
			wantTitle: "Channel renamed to #new-name", wantOK: true,
		},
		{
			name: "channel deleted",
			envelope: slackEnvelope("EvDel", map[string]any{
				"type": "channel_deleted", "channel": "C123",
			}),
			wantType: "slack.channel.deleted", wantExt: "EvDel",
			wantTitle: "Channel C123 deleted", wantOK: true,
		},
		{
			name: "member joined",
			envelope: slackEnvelope("EvJoin", map[string]any{
				"type": "member_joined_channel", "user": "U9", "channel": "C123",
			}),
			wantType: "slack.member.joined", wantExt: "EvJoin",
			wantTitle: "Member joined C123", wantOK: true,
		},
		{
			name: "member left",
			envelope: slackEnvelope("EvLeave", map[string]any{
				"type": "member_left_channel", "user": "U9", "channel": "C123",
			}),
			wantType: "slack.member.left", wantExt: "EvLeave",
			wantTitle: "Member left C123", wantOK: true,
		},
		{
			name:     "url verification is not mapped here",
			envelope: map[string]any{"type": "url_verification", "challenge": "abc"},
		},
		{
			name: "app_home_opened ignored",
			envelope: slackEnvelope("EvHome", map[string]any{
				"type": "app_home_opened", "user": "U1",
			}),
		},
		{
			name: "fallback external id when event_id missing",
			envelope: map[string]any{
				"type": "event_callback",
				"event": map[string]any{
					"type": "message", "channel": "C123", "user": "U1",
					"text": "hi", "ts": "1360782804.083113",
				},
			},
			wantType:  "slack.message.posted",
			wantExt:   "slack.message.posted:C123:1360782804.083113",
			wantTitle: "Message in C123: hi", wantOK: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := slackMapEvent(tc.envelope)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantType, got.Type)
			require.Equal(t, tc.wantExt, got.ExternalID)
			require.Equal(t, tc.wantTitle, got.Title)
			if ok && tc.envelope != nil {
				if _, has := tc.envelope["event_time"]; has || eventHasTS(tc.envelope) {
					require.NotNil(t, got.OccurredAt)
					require.False(t, got.OccurredAt.IsZero())
					require.Equal(t, time.UTC, got.OccurredAt.Location())
				}
			}
		})
	}
}

func eventHasTS(envelope map[string]any) bool {
	event, _ := envelope["event"].(map[string]any)
	if event == nil {
		return false
	}
	return event["ts"] != nil || event["event_ts"] != nil
}

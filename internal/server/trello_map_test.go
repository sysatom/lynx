package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func trelloEnvelope(id, typ string, data map[string]any) map[string]any {
	return map[string]any{
		"action": map[string]any{
			"id":   id,
			"type": typ,
			"date": "2013-05-28T16:12:31.887Z",
			"data": data,
		},
		"model": map[string]any{"id": "board1", "name": "Roadmap"},
	}
}

func TestTrelloMapEvent_MapsCommonActions(t *testing.T) {
	card := map[string]any{"id": "c1", "name": "Ship it", "shortLink": "AbCdEfGh"}
	board := map[string]any{"id": "b1", "name": "Roadmap", "shortLink": "BdLink"}
	list := map[string]any{"id": "l1", "name": "Doing"}

	cases := []struct {
		name      string
		envelope  map[string]any
		wantType  string
		wantExt   string
		wantTitle string
		wantOK    bool
	}{
		{
			name:     "card created",
			envelope: trelloEnvelope("a1", "createCard", map[string]any{"board": board, "card": card, "list": list}),
			wantType: "trello.card.created", wantExt: "a1",
			wantTitle: "Card created on Roadmap: Ship it", wantOK: true,
		},
		{
			name:     "card copied",
			envelope: trelloEnvelope("a1c", "copyCard", map[string]any{"board": board, "card": card}),
			wantType: "trello.card.copied", wantExt: "a1c",
			wantTitle: "Card copied on Roadmap: Ship it", wantOK: true,
		},
		{
			name: "card moved",
			envelope: trelloEnvelope("a2", "updateCard", map[string]any{
				"board": board, "card": card,
				"listAfter":  map[string]any{"id": "l2", "name": "Done"},
				"listBefore": list,
				"old":        map[string]any{"idList": "l1"},
			}),
			wantType: "trello.card.moved", wantExt: "a2",
			wantTitle: "Card moved to Done on Roadmap: Ship it", wantOK: true,
		},
		{
			name: "card archived",
			envelope: trelloEnvelope("a3", "updateCard", map[string]any{
				"board": board, "card": map[string]any{"id": "c1", "name": "Ship it", "closed": true},
				"old": map[string]any{"closed": false},
			}),
			wantType: "trello.card.archived", wantExt: "a3",
			wantTitle: "Card archived on Roadmap: Ship it", wantOK: true,
		},
		{
			name: "card unarchived",
			envelope: trelloEnvelope("a3u", "updateCard", map[string]any{
				"board": board, "card": map[string]any{"id": "c1", "name": "Ship it", "closed": false},
				"old": map[string]any{"closed": true},
			}),
			wantType: "trello.card.unarchived", wantExt: "a3u",
			wantTitle: "Card unarchived on Roadmap: Ship it", wantOK: true,
		},
		{
			name: "due date changed",
			envelope: trelloEnvelope("a4", "updateCard", map[string]any{
				"board": board, "card": card, "old": map[string]any{"due": nil},
			}),
			wantType: "trello.card.due_changed", wantExt: "a4",
			wantTitle: "Due date changed on Roadmap: Ship it", wantOK: true,
		},
		{
			name: "pos-only update is ignored",
			envelope: trelloEnvelope("a5", "updateCard", map[string]any{
				"board": board, "card": card, "old": map[string]any{"pos": float64(1)},
			}),
		},
		{
			name: "comment added",
			envelope: trelloEnvelope("a6", "commentCard", map[string]any{
				"board": board, "card": card, "text": "Looks good",
			}),
			wantType: "trello.comment.added", wantExt: "a6",
			wantTitle: "Comment on Roadmap: Ship it: Looks good", wantOK: true,
		},
		{
			name: "checklist item completed",
			envelope: trelloEnvelope("a7", "updateCheckItemStateOnCard", map[string]any{
				"board": board, "card": card,
				"checkItem": map[string]any{"id": "i1", "name": "Write tests", "state": "complete"},
			}),
			wantType: "trello.checklist.item_updated", wantExt: "a7",
			wantTitle: "Checklist item completed on Roadmap: Ship it: Write tests", wantOK: true,
		},
		{
			name:     "list created",
			envelope: trelloEnvelope("a8", "createList", map[string]any{"board": board, "list": list}),
			wantType: "trello.list.created", wantExt: "a8",
			wantTitle: "List created Doing on Roadmap", wantOK: true,
		},
		{
			name: "list renamed",
			envelope: trelloEnvelope("a9", "updateList", map[string]any{
				"board": board, "list": map[string]any{"id": "l1", "name": "In progress"},
				"old": map[string]any{"name": "Doing"},
			}),
			wantType: "trello.list.renamed", wantExt: "a9",
			wantTitle: "List renamed In progress on Roadmap", wantOK: true,
		},
		{
			name: "list archived",
			envelope: trelloEnvelope("a9a", "updateList", map[string]any{
				"board": board, "list": map[string]any{"id": "l1", "name": "Doing", "closed": true},
				"old": map[string]any{"closed": false},
			}),
			wantType: "trello.list.archived", wantExt: "a9a",
			wantTitle: "List archived Doing on Roadmap", wantOK: true,
		},
		{
			name: "board renamed",
			envelope: trelloEnvelope("a10", "updateBoard", map[string]any{
				"board": map[string]any{"id": "b1", "name": "New name"},
				"old":   map[string]any{"name": "Roadmap"},
			}),
			wantType: "trello.board.renamed", wantExt: "a10",
			wantTitle: "Board renamed: New name", wantOK: true,
		},
		{
			name: "member added",
			envelope: trelloEnvelope("a11", "addMemberToBoard", map[string]any{
				"board": board, "member": map[string]any{"id": "m2", "name": "Ada"},
			}),
			wantType: "trello.board.member_added", wantExt: "a11",
			wantTitle: "Member added to Roadmap: Ada", wantOK: true,
		},
		{
			name: "member removed",
			envelope: trelloEnvelope("a12", "removeMemberFromBoard", map[string]any{
				"board": board, "member": map[string]any{"id": "m2", "name": "Ada"},
			}),
			wantType: "trello.board.member_removed", wantExt: "a12",
			wantTitle: "Member removed from Roadmap: Ada", wantOK: true,
		},
		{
			name:     "label add is ignored",
			envelope: trelloEnvelope("a13", "addLabelToCard", map[string]any{"board": board, "card": card}),
		},
		{
			name:     "missing action is ignored",
			envelope: map[string]any{"model": map[string]any{"id": "x"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := trelloMapEvent(tc.envelope)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantType, got.Type)
			require.Equal(t, tc.wantExt, got.ExternalID)
			require.Equal(t, tc.wantTitle, got.Title)
			if ok {
				require.NotNil(t, got.OccurredAt)
				require.True(t, got.OccurredAt.Equal(time.Date(2013, 5, 28, 16, 12, 31, 887000000, time.UTC)))
			}
		})
	}
}

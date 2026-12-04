package trello

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type trelloMappedEvent struct {
	Type       string
	ExternalID string
	Title      string
	OccurredAt *time.Time
}

const trelloTitleMaxRunes = 120

// trelloMapEvent maps a Trello webhook envelope (action + model) to a
// RawEvent. Unmapped or noisy actions return ok=false so the handler
// can acknowledge them without ingesting.
func trelloMapEvent(envelope map[string]any) (trelloMappedEvent, bool) {
	if envelope == nil {
		return trelloMappedEvent{}, false
	}
	action, _ := envelope["action"].(map[string]any)
	if action == nil {
		return trelloMappedEvent{}, false
	}
	kind := trelloString(action["type"])
	data, _ := action["data"].(map[string]any)
	if data == nil {
		data = map[string]any{}
	}
	typ, title, ok := trelloMapAction(kind, data)
	if !ok {
		return trelloMappedEvent{}, false
	}
	out := trelloMappedEvent{
		Type:       typ,
		Title:      title,
		ExternalID: trelloString(action["id"]),
		OccurredAt: trelloParseTime(action["date"]),
	}
	if out.ExternalID == "" {
		return trelloMappedEvent{}, false
	}
	return out, true
}

func trelloMapAction(kind string, data map[string]any) (string, string, bool) {
	board := trelloRefName(data, "board")
	card := trelloRefName(data, "card")
	list := trelloRefName(data, "list")
	if typ, title, ok := trelloMapCardAction(kind, data, board, card); ok || typ != "" || trelloIsCardKind(kind) {
		return typ, title, ok
	}
	if typ, title, ok := trelloMapListAction(kind, data, board, list); ok || trelloIsListKind(kind) {
		return typ, title, ok
	}
	return trelloMapBoardAction(kind, data, board)
}

func trelloIsCardKind(kind string) bool {
	switch kind {
	case "createCard", "copyCard", "deleteCard", "updateCard", "commentCard", "updateCheckItemStateOnCard", "updateCheckItem", "moveCardToBoard", "moveCardFromBoard":
		return true
	default:
		return false
	}
}

func trelloIsListKind(kind string) bool {
	return kind == "createList" || kind == "updateList"
}

func trelloMapCardAction(kind string, data map[string]any, board, card string) (string, string, bool) {
	switch kind {
	case "createCard":
		return "trello.card.created", trelloBoardCardTitle("Card created", board, card), true
	case "copyCard":
		return "trello.card.copied", trelloBoardCardTitle("Card copied", board, card), true
	case "deleteCard":
		return "trello.card.deleted", trelloBoardCardTitle("Card deleted", board, card), true
	case "updateCard":
		return trelloMapUpdateCard(data, board, card)
	case "commentCard":
		title := trelloBoardCardTitle("Comment", board, card)
		if text := trelloTruncate(trelloString(data["text"])); text != "" {
			title += ": " + text
		}
		return "trello.comment.added", title, true
	case "updateCheckItemStateOnCard", "updateCheckItem":
		return trelloMapChecklistItem(data, board, card)
	case "moveCardToBoard", "moveCardFromBoard":
		return "trello.card.moved", trelloMovedTitle(data, board, card), true
	default:
		return "", "", false
	}
}

func trelloMapChecklistItem(data map[string]any, board, card string) (string, string, bool) {
	item := trelloRefName(data, "checkItem")
	state := trelloCheckItemState(data)
	verb := "Checklist item updated"
	if state == "complete" {
		verb = "Checklist item completed"
	} else if state == "incomplete" {
		verb = "Checklist item marked incomplete"
	}
	title := trelloBoardCardTitle(verb, board, card)
	if item != "" {
		title += ": " + item
	}
	return "trello.checklist.item_updated", title, true
}

func trelloMapListAction(kind string, data map[string]any, board, list string) (string, string, bool) {
	switch kind {
	case "createList":
		return "trello.list.created", trelloBoardTitle("List created", board, list), true
	case "updateList":
		return trelloMapUpdateList(data, board, list)
	default:
		return "", "", false
	}
}

func trelloMapBoardAction(kind string, data map[string]any, board string) (string, string, bool) {
	switch kind {
	case "createBoard":
		return "trello.board.created", trelloNamed("Board created", board), true
	case "updateBoard":
		old, _ := data["old"].(map[string]any)
		if _, ok := old["name"]; ok {
			return "trello.board.renamed", trelloNamed("Board renamed", board), true
		}
		return "", "", false
	case "addMemberToBoard":
		return "trello.board.member_added", trelloMemberBoardTitle("Member added to", board, data), true
	case "removeMemberFromBoard":
		return "trello.board.member_removed", trelloMemberBoardTitle("Member removed from", board, data), true
	default:
		return "", "", false
	}
}

func trelloMapUpdateCard(data map[string]any, board, card string) (string, string, bool) {
	old, _ := data["old"].(map[string]any)
	if old == nil {
		return "", "", false
	}
	if _, ok := old["idList"]; ok {
		return "trello.card.moved", trelloMovedTitle(data, board, card), true
	}
	if _, ok := old["idBoard"]; ok {
		return "trello.card.moved", trelloMovedTitle(data, board, card), true
	}
	if v, ok := old["closed"]; ok {
		if trelloBool(trelloCardClosed(data), !trelloBool(v, false)) {
			return "trello.card.archived", trelloBoardCardTitle("Card archived", board, card), true
		}
		return "trello.card.unarchived", trelloBoardCardTitle("Card unarchived", board, card), true
	}
	if _, ok := old["due"]; ok {
		return "trello.card.due_changed", trelloBoardCardTitle("Due date changed", board, card), true
	}
	if _, ok := old["dueComplete"]; ok {
		return "trello.card.due_changed", trelloBoardCardTitle("Due date changed", board, card), true
	}
	if _, ok := old["name"]; ok {
		return "trello.card.updated", trelloBoardCardTitle("Card renamed", board, card), true
	}
	if _, ok := old["desc"]; ok {
		return "trello.card.updated", trelloBoardCardTitle("Card updated", board, card), true
	}
	// pos-only and other noise (cover, subscribed, etc.)
	return "", "", false
}

func trelloMapUpdateList(data map[string]any, board, list string) (string, string, bool) {
	old, _ := data["old"].(map[string]any)
	if old == nil {
		return "", "", false
	}
	if v, ok := old["closed"]; ok {
		if trelloListClosed(data, v) {
			return "trello.list.archived", trelloBoardTitle("List archived", board, list), true
		}
		return "trello.list.unarchived", trelloBoardTitle("List unarchived", board, list), true
	}
	if _, ok := old["name"]; ok {
		return "trello.list.renamed", trelloBoardTitle("List renamed", board, list), true
	}
	return "", "", false
}

func trelloCardClosed(data map[string]any) any {
	if card, ok := data["card"].(map[string]any); ok {
		return card["closed"]
	}
	return nil
}

func trelloListClosed(data map[string]any, old any) bool {
	if list, ok := data["list"].(map[string]any); ok {
		return trelloBool(list["closed"], !trelloBool(old, false))
	}
	return !trelloBool(old, false)
}

func trelloBool(v any, fallback bool) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1"
	default:
		return fallback
	}
}

func trelloCheckItemState(data map[string]any) string {
	if item, ok := data["checkItem"].(map[string]any); ok {
		return strings.ToLower(trelloString(item["state"]))
	}
	return ""
}

func trelloRefName(data map[string]any, key string) string {
	if obj, ok := data[key].(map[string]any); ok {
		if name := trelloTruncate(trelloString(obj["name"])); name != "" {
			return name
		}
		return trelloString(obj["id"])
	}
	return ""
}

func trelloNamed(prefix, name string) string {
	if name == "" {
		return prefix
	}
	return prefix + ": " + name
}

func trelloBoardCardTitle(prefix, board, card string) string {
	title := prefix
	if board != "" {
		title += " on " + board
	}
	if card != "" {
		title += ": " + card
	}
	return title
}

func trelloBoardTitle(prefix, board, list string) string {
	title := prefix
	if list != "" {
		title += " " + list
	}
	if board != "" {
		title += " on " + board
	}
	return strings.TrimSpace(title)
}

func trelloMovedTitle(data map[string]any, board, card string) string {
	dest := trelloRefName(data, "listAfter")
	if dest == "" {
		dest = trelloRefName(data, "list")
	}
	prefix := "Card moved"
	if dest != "" {
		prefix = "Card moved to " + dest
	}
	return trelloBoardCardTitle(prefix, board, card)
}

func trelloMemberBoardTitle(prefix, board string, data map[string]any) string {
	who := trelloRefName(data, "member")
	if who == "" {
		if mem, ok := data["idMember"].(string); ok {
			who = mem
		}
	}
	title := strings.TrimSpace(prefix + " " + board)
	if who != "" {
		title += ": " + who
	}
	return strings.TrimSpace(title)
}

func trelloString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	default:
		return ""
	}
}

func trelloParseTime(v any) *time.Time {
	s := trelloString(v)
	if s == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		t = t.UTC()
		return &t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		t = t.UTC()
		return &t
	}
	return nil
}

func trelloTruncate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
	if utf8.RuneCountInString(s) <= trelloTitleMaxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:trelloTitleMaxRunes-1])) + "…"
}

func trelloBoardID(envelope map[string]any) (id, name string) {
	action, _ := envelope["action"].(map[string]any)
	if action == nil {
		return "", ""
	}
	data, _ := action["data"].(map[string]any)
	if data == nil {
		return "", ""
	}
	board, _ := data["board"].(map[string]any)
	return trelloString(board["id"]), trelloString(board["name"])
}

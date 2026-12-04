package server

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// slackMappedEvent is one Events API callback mapped onto a RawEvent.
type slackMappedEvent struct {
	Type       string
	ExternalID string
	Title      string
	OccurredAt *time.Time
}

const slackTitleMaxRunes = 120

// Message subtypes that would flood the Events list or duplicate a
// more specific event already mapped elsewhere. file_share is kept
// because it is a meaningful message in a conversation.
var slackIgnoredMessageSubtypes = map[string]bool{
	"bot_message":       true,
	"message_changed":   true,
	"message_deleted":   true,
	"message_replied":   true,
	"thread_broadcast":  true,
	"channel_join":      true,
	"channel_leave":     true,
	"channel_topic":     true,
	"channel_purpose":   true,
	"channel_name":      true,
	"channel_archive":   true,
	"channel_unarchive": true,
	"group_join":        true,
	"group_leave":       true,
	"group_topic":       true,
	"group_purpose":     true,
	"group_name":        true,
	"group_archive":     true,
	"group_unarchive":   true,
}

// slackMapEvent maps a parsed Slack Events API envelope to a RawEvent.
// url_verification is handled by the HTTP handler, not here. Unmapped
// or ignored events return ok=false so the handler can acknowledge
// them without ingesting.
func slackMapEvent(envelope map[string]any) (slackMappedEvent, bool) {
	if envelope == nil {
		return slackMappedEvent{}, false
	}
	if slackString(envelope["type"]) != "event_callback" {
		return slackMappedEvent{}, false
	}
	event, _ := envelope["event"].(map[string]any)
	if event == nil {
		return slackMappedEvent{}, false
	}
	kind := slackString(event["type"])
	typ, title, ok := slackMapKind(kind, event)
	if !ok {
		return slackMappedEvent{}, false
	}
	out := slackMappedEvent{
		Type:       typ,
		Title:      title,
		ExternalID: slackString(envelope["event_id"]),
		OccurredAt: slackTime(event["ts"], event["event_ts"], envelope["event_time"]),
	}
	if out.ExternalID == "" {
		out.ExternalID = slackFallbackExternalID(out.Type, event)
	}
	if out.ExternalID == "" {
		return slackMappedEvent{}, false
	}
	return out, true
}

func slackMapKind(kind string, event map[string]any) (string, string, bool) {
	switch kind {
	case "app_mention":
		if slackIsBotEcho(event) {
			return "", "", false
		}
		return "slack.app.mentioned", slackMessageTitle("Mentioned in", event), true
	case "message":
		if !slackIngestMessage(event) {
			return "", "", false
		}
		return "slack.message.posted", slackMessageTitle("Message in", event), true
	case "reaction_added":
		return "slack.reaction.added", slackReactionTitle("added", event), true
	case "reaction_removed":
		return "slack.reaction.removed", slackReactionTitle("removed", event), true
	case "channel_created":
		return "slack.channel.created", "Channel " + slackChannelRef(event) + " created", true
	case "channel_archive":
		return "slack.channel.archived", "Channel " + slackChannelRef(event) + " archived", true
	case "channel_unarchive":
		return "slack.channel.unarchived", "Channel " + slackChannelRef(event) + " unarchived", true
	case "channel_rename":
		return "slack.channel.renamed", "Channel renamed to " + slackChannelRef(event), true
	case "channel_deleted":
		return "slack.channel.deleted", "Channel " + slackChannelRef(event) + " deleted", true
	case "member_joined_channel":
		return "slack.member.joined", "Member joined " + slackChannelRef(event), true
	case "member_left_channel":
		return "slack.member.left", "Member left " + slackChannelRef(event), true
	default:
		return "", "", false
	}
}

func slackIngestMessage(event map[string]any) bool {
	if slackIsBotEcho(event) {
		return false
	}
	if hidden, ok := event["hidden"].(bool); ok && hidden {
		return false
	}
	subtype := slackString(event["subtype"])
	return subtype == "" || !slackIgnoredMessageSubtypes[subtype]
}

func slackIsBotEcho(event map[string]any) bool {
	if slackString(event["subtype"]) == "bot_message" {
		return true
	}
	if slackString(event["bot_id"]) != "" {
		return true
	}
	user := slackString(event["user"])
	return strings.HasPrefix(user, "B")
}

func slackMessageTitle(prefix string, event map[string]any) string {
	title := prefix + " " + slackChannelRef(event)
	if text := slackTruncate(slackString(event["text"])); text != "" {
		title += ": " + text
	}
	return title
}

func slackReactionTitle(verb string, event map[string]any) string {
	reaction := strings.Trim(slackString(event["reaction"]), ":")
	if reaction == "" {
		reaction = "reaction"
	}
	return ":" + reaction + ": " + verb + " in " + slackChannelRef(event)
}

func slackChannelRef(event map[string]any) string {
	name := slackChannelName(event)
	if name != "" {
		if !strings.HasPrefix(name, "#") {
			return "#" + name
		}
		return name
	}
	if id := slackChannelID(event); id != "" {
		return id
	}
	return "a channel"
}

func slackChannelID(event map[string]any) string {
	switch ch := event["channel"].(type) {
	case string:
		if ch != "" {
			return ch
		}
	case map[string]any:
		if id := slackString(ch["id"]); id != "" {
			return id
		}
	}
	if item, ok := event["item"].(map[string]any); ok {
		if id := slackString(item["channel"]); id != "" {
			return id
		}
	}
	return slackString(event["channel_id"])
}

func slackChannelName(event map[string]any) string {
	if ch, ok := event["channel"].(map[string]any); ok {
		if name := slackString(ch["name"]); name != "" {
			return name
		}
	}
	return slackString(event["channel_name"])
}

func slackFallbackExternalID(typ string, event map[string]any) string {
	switch typ {
	case "slack.app.mentioned", "slack.message.posted":
		return typ + ":" + slackChannelID(event) + ":" + slackString(event["ts"])
	case "slack.reaction.added", "slack.reaction.removed":
		item, _ := event["item"].(map[string]any)
		return typ + ":" + slackString(item["channel"]) + ":" + slackString(item["ts"]) + ":" + slackString(event["user"]) + ":" + slackString(event["reaction"])
	case "slack.channel.created", "slack.channel.archived", "slack.channel.unarchived", "slack.channel.renamed", "slack.channel.deleted":
		return typ + ":" + slackChannelID(event)
	case "slack.member.joined", "slack.member.left":
		return typ + ":" + slackChannelID(event) + ":" + slackString(event["user"])
	}
	return typ
}

func slackString(v any) string {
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

func slackTime(values ...any) *time.Time {
	for _, v := range values {
		if t := slackParseTime(v); t != nil {
			return t
		}
	}
	return nil
}

func slackParseTime(v any) *time.Time {
	switch t := v.(type) {
	case float64:
		return slackUnix(t)
	case int:
		return slackUnix(float64(t))
	case int64:
		return slackUnix(float64(t))
	case string:
		if t == "" {
			return nil
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return nil
		}
		return slackUnix(f)
	default:
		return nil
	}
}

func slackUnix(f float64) *time.Time {
	if f <= 0 {
		return nil
	}
	sec := int64(f)
	nsec := int64((f - float64(sec)) * 1e9)
	out := time.Unix(sec, nsec).UTC()
	return &out
}

func slackTruncate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
	if utf8.RuneCountInString(s) <= slackTitleMaxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:slackTitleMaxRunes-1])) + "…"
}

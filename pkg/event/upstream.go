package event

import (
	"net/url"
	"strings"

	"github.com/bytedance/sonic"
)

// UpstreamURL returns the http(s) page for the object a RawEvent describes,
// when the stored payload already contains one. It does not invent a
// service homepage or a new stored field. An empty result means the
// panel should leave Source unlinked.
func UpstreamURL(source, typ string, payload []byte) string {
	if len(payload) == 0 {
		return ""
	}
	var data map[string]any
	if err := sonic.Unmarshal(payload, &data); err != nil || data == nil {
		return ""
	}
	source = strings.ToLower(strings.TrimSpace(source))
	typ = strings.ToLower(strings.TrimSpace(typ))
	if u := sourceUpstreamURL(source, typ, data); u != "" {
		return u
	}
	return firstSafeURL(data,
		[]string{"html_url"},
		[]string{"url"},
		[]string{"link"},
		[]string{"generatorURL"},
		[]string{"content", "url"},
	)
}

func sourceUpstreamURL(source, typ string, data map[string]any) string {
	switch source {
	case "github":
		return githubUpstreamURL(typ, data)
	case "slack":
		return slackUpstreamURL(data)
	case "trello":
		return trelloUpstreamURL(data)
	case "karakeep":
		return firstSafeURL(data, []string{"content", "url"})
	case "grafana":
		return firstSafeURL(data, []string{"generatorURL"})
	case "drone":
		return firstSafeURL(data, []string{"link"})
	case "gitea":
		return firstSafeURL(data, []string{"html_url"}, []string{"pull_request", "html_url"})
	}
	return ""
}

func githubUpstreamURL(typ string, data map[string]any) string {
	switch {
	case strings.HasPrefix(typ, "github.issue."):
		return firstSafeURL(data, []string{"issue", "html_url"})
	case strings.HasPrefix(typ, "github.pull_request."):
		return firstSafeURL(data, []string{"pull_request", "html_url"})
	case strings.HasPrefix(typ, "github.release."):
		return firstSafeURL(data, []string{"release", "html_url"})
	case strings.HasPrefix(typ, "github.discussion."):
		return firstSafeURL(data, []string{"discussion", "html_url"})
	case typ == "github.repo.pushed":
		return firstSafeURL(data,
			[]string{"compare"},
			[]string{"head_commit", "html_url"},
			[]string{"head_commit", "url"},
		)
	case typ == "github.repo.forked":
		return firstSafeURL(data, []string{"forkee", "html_url"})
	case strings.HasPrefix(typ, "github."):
		return firstSafeURL(data,
			[]string{"issue", "html_url"},
			[]string{"pull_request", "html_url"},
			[]string{"release", "html_url"},
			[]string{"discussion", "html_url"},
			[]string{"repository", "html_url"},
		)
	}
	return ""
}

func trelloUpstreamURL(data map[string]any) string {
	action, _ := data["action"].(map[string]any)
	src := action
	if src == nil {
		src = data
	}
	inner, _ := src["data"].(map[string]any)
	if inner == nil {
		inner = src
	}
	if u := trelloShortLink(inner, "card", "c"); u != "" {
		return u
	}
	if u := trelloShortLink(inner, "board", "b"); u != "" {
		return u
	}
	return firstSafeURL(data, []string{"action", "data", "card", "url"}, []string{"action", "data", "board", "url"})
}

func trelloShortLink(data map[string]any, key, kind string) string {
	obj, _ := data[key].(map[string]any)
	if obj == nil {
		return ""
	}
	link := strings.TrimSpace(lookupString(obj, "shortLink"))
	if link == "" {
		link = strings.TrimSpace(lookupString(obj, "shortUrl"))
		if u := safeHTTPURL(link); u != "" {
			return u
		}
		return ""
	}
	return "https://trello.com/" + kind + "/" + link
}

func slackUpstreamURL(data map[string]any) string {
	event, _ := data["event"].(map[string]any)
	if event == nil {
		event = data
	}
	channel := slackPayloadChannel(event)
	ts := lookupString(event, "ts")
	if ts == "" {
		ts = lookupString(event, "event_ts")
	}
	if ts == "" {
		if item, ok := event["item"].(map[string]any); ok {
			if channel == "" {
				channel = lookupString(item, "channel")
			}
			ts = lookupString(item, "ts")
		}
	}
	return slackPermalink(channel, ts)
}

func slackPayloadChannel(event map[string]any) string {
	if event == nil {
		return ""
	}
	if s := lookupString(event, "channel"); s != "" {
		return s
	}
	if s := lookupString(event, "channel", "id"); s != "" {
		return s
	}
	if s := lookupString(event, "item", "channel"); s != "" {
		return s
	}
	return lookupString(event, "channel_id")
}

func slackPermalink(channel, ts string) string {
	channel = strings.TrimSpace(channel)
	ts = strings.TrimSpace(ts)
	if channel == "" || ts == "" {
		return ""
	}
	compact := strings.ReplaceAll(ts, ".", "")
	return "https://slack.com/archives/" + channel + "/p" + compact
}

func firstSafeURL(data map[string]any, paths ...[]string) string {
	for _, path := range paths {
		if u := safeHTTPURL(lookupString(data, path...)); u != "" {
			return u
		}
	}
	return ""
}

func lookupString(data map[string]any, path ...string) string {
	var cur any = data
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = obj[key]
	}
	s, ok := cur.(string)
	if !ok {
		return ""
	}
	return s
}

func safeHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	if isAPIURL(u) {
		return ""
	}
	return raw
}

func isAPIURL(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if host == "api.github.com" {
		return true
	}
	path := strings.ToLower(u.EscapedPath())
	return strings.Contains(path, "/api/") || strings.HasSuffix(path, "/api")
}

package webhook

import (
	"errors"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/connector/gitea"
	"github.com/sysatom/lynx/pkg/connector/grafana"
	"github.com/sysatom/lynx/pkg/connector/uptimekuma"
	"github.com/sysatom/lynx/pkg/event"
)

// Known presets for the inbound webhook receiver.
const (
	PresetGeneric      = "generic"
	PresetAlertmanager = "alertmanager"
	PresetGitea        = "gitea"
	PresetGrafana      = "grafana"
	PresetUptimeKuma   = "uptimekuma"
)

// KnownPreset reports whether name is a shipped mapper.
func KnownPreset(name string) bool {
	switch NormalizePreset(name) {
	case PresetGeneric, PresetAlertmanager, PresetGitea, PresetGrafana, PresetUptimeKuma:
		return true
	default:
		return false
	}
}

// NormalizePreset maps aliases (forgejo, kuma, nas) onto a shipped preset.
func NormalizePreset(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "hook", "webhook", "generic":
		return PresetGeneric
	case "alertmanager", "prometheus", "am":
		return PresetAlertmanager
	case "gitea", "forgejo":
		return PresetGitea
	case "grafana":
		return PresetGrafana
	case "uptimekuma", "uptime-kuma", "kuma":
		return PresetUptimeKuma
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

// Map converts a webhook request into IngestItems. The RawEvent model is
// unchanged: severity is expressed by choosing a type whose catalog
// severity matches, or a "{source}.event.{severity}" type.
func Map(req Request, opt MapOptions) ([]event.IngestItem, error) {
	payload := req.Payload
	if payload == nil && len(req.Body) > 0 {
		var v any
		if err := jsonUnmarshal(req.Body, &v); err != nil {
			return nil, errors.New("invalid json")
		}
		payload = v
	}
	req.Payload = payload
	opt = mergeQueryOptions(req, opt)
	switch NormalizePreset(req.Preset) {
	case PresetAlertmanager:
		return mapAlertmanager(payload, opt, "alertmanager")
	case PresetGrafana:
		return mapAlertmanager(payload, opt, "grafana")
	case PresetGitea:
		return mapGitea(req, opt)
	case PresetUptimeKuma:
		return mapUptimeKuma(payload, opt)
	default:
		return mapGeneric(payload, opt)
	}
}

func jsonUnmarshal(b []byte, v any) error {
	return sonicUnmarshal(b, v)
}

func mergeQueryOptions(req Request, opt MapOptions) MapOptions {
	q := func(name string) string {
		if req.Query == nil {
			return ""
		}
		return strings.TrimSpace(req.Query(name))
	}
	if opt.Source == "" {
		opt.Source = q("source")
	}
	if opt.Type == "" {
		opt.Type = q("type")
	}
	if opt.Title == "" {
		opt.Title = q("title")
	}
	if opt.Severity == "" {
		opt.Severity = q("severity")
	}
	if opt.ExternalID == "" {
		opt.ExternalID = q("external_id")
	}
	if opt.SourcePath == "" {
		opt.SourcePath = q("source_path")
	}
	if opt.TypePath == "" {
		opt.TypePath = q("type_path")
	}
	if opt.TitlePath == "" {
		opt.TitlePath = q("title_path")
	}
	if opt.SeverityPath == "" {
		opt.SeverityPath = q("severity_path")
	}
	if opt.ExternalPath == "" {
		opt.ExternalPath = q("external_id_path")
	}
	if opt.OccurredPath == "" {
		opt.OccurredPath = q("occurred_at_path")
	}
	return opt
}

func mapGeneric(payload any, opt MapOptions) ([]event.IngestItem, error) {
	if m := stringMap(payload); m != nil {
		if raw, ok := m["events"]; ok {
			if list, ok := raw.([]any); ok {
				out := make([]event.IngestItem, 0, len(list))
				for _, el := range list {
					item, err := decodeIngestItem(el)
					if err != nil {
						return nil, err
					}
					out = append(out, applyOptions(item, el, opt))
				}
				return out, nil
			}
		}
		if strField(m, "source") != "" || strField(m, "type") != "" || strField(m, "external_id") != "" {
			item, err := decodeIngestItem(m)
			if err != nil {
				return nil, err
			}
			return []event.IngestItem{applyOptions(item, m, opt)}, nil
		}
	}
	item := event.IngestItem{Payload: mustJSON(payload)}
	return []event.IngestItem{applyOptions(item, payload, opt)}, nil
}

func decodeIngestItem(v any) (event.IngestItem, error) {
	raw := mustJSON(v)
	var item event.IngestItem
	if err := sonicUnmarshal(raw, &item); err != nil {
		return event.IngestItem{}, errors.New("invalid event")
	}
	if len(item.Payload) == 0 {
		item.Payload = raw
	}
	return item, nil
}

func alertPresetType(kind, status, sev, override string) string {
	if override != "" {
		return override
	}
	if kind == "grafana" {
		if status == "resolved" {
			return grafana.TypeAlertResolved
		}
		return grafana.TypeAlertFiring
	}
	if status == "resolved" {
		return TypeAlertmanagerResolved
	}
	if sev != "" {
		return "alertmanager.alert." + sev
	}
	return TypeAlertmanagerWarning
}

func alertPresetTitle(labels, annotations map[string]any, typ string) string {
	title := strField(annotations, "summary", "title")
	if title == "" {
		title = strField(labels, "alertname", "alert_name")
	}
	if title == "" {
		return typ
	}
	return title
}

func mapAlertmanager(payload any, opt MapOptions, defaultSource string) ([]event.IngestItem, error) {
	m := stringMap(payload)
	if m == nil {
		return nil, errors.New("invalid json")
	}
	alerts, _ := m["alerts"].([]any)
	if len(alerts) == 0 {
		return nil, nil
	}
	if opt.Source == "" {
		opt.Source = defaultSource
	}
	out := make([]event.IngestItem, 0, len(alerts))
	for _, el := range alerts {
		alert := stringMap(el)
		if alert == nil {
			continue
		}
		labels := stringMap(alert["labels"])
		annotations := stringMap(alert["annotations"])
		status := strings.ToLower(strField(alert, "status"))
		sev := NormalizeSeverity(strField(labels, "severity", "severity_level"))
		typ := alertPresetType(defaultSource, status, sev, opt.Type)
		title := alertPresetTitle(labels, annotations, typ)
		ext := strField(alert, "fingerprint")
		if ext == "" {
			ext = fingerprint(opt.Source, typ, alert)
		}
		item := event.IngestItem{
			Source:     opt.Source,
			ExternalID: ext,
			Type:       typ,
			Title:      title,
			Payload:    mustJSON(alert),
		}
		if t, ok := parseTime(strField(alert, "startsAt", "starts_at")); ok {
			item.OccurredAt = &t
		}
		if opt.Title != "" {
			item.Title = opt.Title
		}
		out = append(out, item)
	}
	return out, nil
}

func mapGitea(req Request, opt MapOptions) ([]event.IngestItem, error) {
	m := stringMap(req.Payload)
	if m == nil {
		return nil, errors.New("invalid json")
	}
	eventName := headerOrQuery(req, "X-Gitea-Event", "X-Forgejo-Event", "X-GitHub-Event")
	action := strField(m, "action")
	typ, ext, title, ok := giteaWebhookEvent(eventName, action, m)
	if !ok {
		if eventName == "" {
			eventName = "event"
		}
		typ = "gitea.webhook." + strings.ReplaceAll(eventName, " ", ".")
		title = eventName
		if action != "" {
			title = eventName + " " + action
		}
		ext = fingerprint("gitea", typ, m)
	}
	source := opt.Source
	if source == "" {
		source = "gitea"
	}
	item := event.IngestItem{
		Source: source, ExternalID: ext, Type: typ, Title: title, Payload: mustJSON(m),
	}
	if opt.Type != "" {
		item.Type = opt.Type
	}
	if opt.Title != "" {
		item.Title = opt.Title
	}
	if opt.ExternalID != "" {
		item.ExternalID = opt.ExternalID
	}
	return []event.IngestItem{item}, nil
}

func giteaWebhookEvent(eventName, action string, payload map[string]any) (typ, ext, title string, ok bool) {
	eventName = strings.ToLower(strings.TrimSpace(eventName))
	action = strings.ToLower(strings.TrimSpace(action))
	repo := stringMap(payload["repository"])
	repoName := strField(repo, "full_name")
	issue := stringMap(payload["issue"])
	pr := stringMap(payload["pull_request"])
	if pr == nil && issue != nil {
		if _, isPR := issue["pull_request"]; isPR && eventName == "pull_request" {
			pr = issue
		}
	}
	switch eventName {
	case "issues":
		return giteaIssueEvent(action, repoName, issue)
	case "pull_request":
		return giteaPullRequestEvent(action, repoName, issue, pr)
	case "push":
		return giteaPushEvent(repoName, payload)
	case "release":
		return giteaReleaseEvent(action, repoName, payload)
	default:
		return "", "", "", false
	}
}

func giteaIssueEvent(action, repoName string, issue map[string]any) (typ, ext, title string, ok bool) {
	n := strField(issue, "number")
	title = strField(issue, "title")
	ext = repoName + "#issue-" + n + "-" + action
	switch action {
	case "opened", "created":
		return gitea.TypeIssueCreated, ext, "Issue opened: " + title, true
	case "closed":
		return gitea.TypeIssueClosed, ext, "Issue closed: " + title, true
	case "reopened":
		return gitea.TypeIssueReopened, ext, "Issue reopened: " + title, true
	default:
		return "", "", "", false
	}
}

func giteaPullRequestEvent(action, repoName string, issue, pr map[string]any) (typ, ext, title string, ok bool) {
	n := strField(pr, "number")
	if n == "" {
		n = strField(issue, "number")
	}
	title = strField(pr, "title")
	if title == "" {
		title = strField(issue, "title")
	}
	ext = repoName + "#pr-" + n + "-" + action
	merged := false
	if pr != nil {
		if v, ok := pr["merged"].(bool); ok {
			merged = v
		}
	}
	switch {
	case action == "opened" || action == "created":
		return gitea.TypePullRequestCreated, ext, "Pull request opened: " + title, true
	case action == "closed" && merged, action == "merged":
		return gitea.TypePullRequestMerged, ext, "Pull request merged: " + title, true
	case action == "closed":
		return gitea.TypePullRequestClosed, ext, "Pull request closed: " + title, true
	case action == "reopened":
		return gitea.TypePullRequestReopened, ext, "Pull request reopened: " + title, true
	default:
		return "", "", "", false
	}
}

func giteaPushEvent(repoName string, payload map[string]any) (typ, ext, title string, ok bool) {
	after := strField(payload, "after")
	ref := strField(payload, "ref")
	ext = repoName + "@" + after
	if after == "" {
		ext = fingerprint("gitea-push", repoName, payload)
	}
	title = "Pushed"
	if ref != "" {
		title = "Pushed " + ref
	}
	return TypeGiteaPushed, ext, title, true
}

func giteaReleaseEvent(action, repoName string, payload map[string]any) (typ, ext, title string, ok bool) {
	rel := stringMap(payload["release"])
	tag := strField(rel, "tag_name")
	ext = repoName + "@release-" + tag + "-" + action
	title = "Release " + action
	if tag != "" {
		title = "Release " + tag
	}
	return TypeGiteaRelease, ext, title, true
}

func mapUptimeKuma(payload any, opt MapOptions) ([]event.IngestItem, error) {
	m := stringMap(payload)
	if m == nil {
		return nil, errors.New("invalid json")
	}
	monitor := stringMap(m["monitor"])
	heartbeat := stringMap(m["heartbeat"])
	name := strField(monitor, "name")
	msg := strField(m, "msg")
	status := strField(heartbeat, "status")
	if status == "" {
		status = stringify(heartbeat["status"])
	}
	typ := TypeUptimeKumaEvent
	switch strings.TrimSpace(status) {
	case "0", "down":
		typ = uptimekuma.TypeMonitorWentDown
	case "1", "up":
		typ = uptimekuma.TypeMonitorRecovered
	case "3", "maintenance":
		typ = uptimekuma.TypeMonitorEnteredMaintenance
	}
	title := msg
	if title == "" {
		title = name
	}
	if title == "" {
		title = typ
	}
	monID := strField(monitor, "id")
	hbTime := strField(heartbeat, "time", "localDateTime")
	ext := monID + "-" + status + "-" + hbTime
	if monID == "" || hbTime == "" {
		ext = fingerprint("uptimekuma", typ, m)
	}
	source := opt.Source
	if source == "" {
		source = "uptimekuma"
	}
	item := event.IngestItem{
		Source: source, ExternalID: ext, Type: typ, Title: title, Payload: mustJSON(m),
	}
	if t, ok := parseTime(hbTime); ok {
		item.OccurredAt = &t
	} else if t, ok := parseTime(strField(heartbeat, "time")); ok {
		item.OccurredAt = &t
	} else if hbTime != "" {
		// Kuma often uses "2026-12-04 08:00:00" already tried; keep payload time off.
		_ = time.Time{}
	}
	return []event.IngestItem{applyOptions(item, m, opt)}, nil
}

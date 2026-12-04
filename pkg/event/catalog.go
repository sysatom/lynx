package event

import (
	"bytes"
	"strings"
	"text/template"
)

// Catalog resolves type → title template and severity.
type Catalog struct {
	entries map[string]TypeCatalogEntry
}

// NewCatalog builds a catalog from entries.
func NewCatalog(entries []TypeCatalogEntry) *Catalog {
	m := make(map[string]TypeCatalogEntry, len(entries))
	for _, e := range entries {
		if e.Severity == "" {
			e.Severity = SeverityInfo
		}
		m[e.Type] = e
	}
	return &Catalog{entries: m}
}

// DefaultCatalog returns built-in types for bootstrapping.
func DefaultCatalog() *Catalog {
	return NewCatalog(DefaultCatalogEntries())
}

// DefaultCatalogEntries returns the built-in type entries. Connector
// packages contribute their own entries, which the server aggregates
// with these via NewCatalog.
func DefaultCatalogEntries() []TypeCatalogEntry {
	return []TypeCatalogEntry{
		{Type: "demo.ping", TitleTemplate: "Ping", Severity: SeverityInfo},
		{Type: "docker.container.created", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityInfo},
		{Type: "docker.container.started", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityInfo},
		{Type: "docker.container.died", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityWarning},
		{Type: "docker.container.oom_killed", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityError},
		{Type: "systemd.unit.failed", TitleTemplate: "systemd: {{.Unit}} failed on {{.Hostname}}", Severity: SeverityError},
		{Type: "systemd.unit.recovered", TitleTemplate: "systemd: {{.Unit}} recovered on {{.Hostname}}", Severity: SeverityInfo},
		{Type: "systemd.unit.changed", TitleTemplate: "systemd: {{.Unit}} is {{.ActiveState}} on {{.Hostname}}", Severity: SeverityInfo},
		{Type: "nut.ups.on_battery", TitleTemplate: "UPS {{.UPS}} is on battery on {{.Hostname}}", Severity: SeverityWarning},
		{Type: "nut.ups.online", TitleTemplate: "UPS {{.UPS}} is back online on {{.Hostname}}", Severity: SeverityInfo},
		{Type: "nut.ups.low_battery", TitleTemplate: "UPS {{.UPS}} reports a low battery on {{.Hostname}}", Severity: SeverityError},
		{Type: "nut.ups.runtime_low", TitleTemplate: "UPS {{.UPS}} runtime is low on {{.Hostname}}", Severity: SeverityWarning},
		{Type: "smart.disk.failed", TitleTemplate: "SMART: {{.Device}} overall health failed on {{.Hostname}}", Severity: SeverityError},
		{Type: "smart.disk.recovered", TitleTemplate: "SMART: {{.Device}} overall health recovered on {{.Hostname}}", Severity: SeverityInfo},
		{Type: "smart.disk.prefail", TitleTemplate: "SMART: {{.Device}} pre-fail attribute {{.AttributeName}} on {{.Hostname}}", Severity: SeverityError},
		{Type: "smart.disk.temperature_high", TitleTemplate: "SMART: {{.Device}} temperature is high on {{.Hostname}}", Severity: SeverityWarning},
		{Type: "smart.disk.temperature_recovered", TitleTemplate: "SMART: {{.Device}} temperature is back to normal on {{.Hostname}}", Severity: SeverityInfo},
		{Type: "github.issue.opened", TitleTemplate: "Issue opened", Severity: SeverityInfo},
		{Type: "github.issue.closed", TitleTemplate: "Issue closed", Severity: SeverityInfo},
		{Type: "github.issue.reopened", TitleTemplate: "Issue reopened", Severity: SeverityInfo},
		{Type: "github.issue.deleted", TitleTemplate: "Issue deleted", Severity: SeverityInfo},
		{Type: "github.repo.pushed", TitleTemplate: "Pushed", Severity: SeverityInfo},
		{Type: "github.pull_request.opened", TitleTemplate: "Pull request opened", Severity: SeverityInfo},
		{Type: "github.pull_request.closed", TitleTemplate: "Pull request closed", Severity: SeverityInfo},
		{Type: "github.pull_request.merged", TitleTemplate: "Pull request merged", Severity: SeverityInfo},
		{Type: "github.pull_request.reopened", TitleTemplate: "Pull request reopened", Severity: SeverityInfo},
		{Type: "github.pull_request.approved", TitleTemplate: "Pull request approved", Severity: SeverityInfo},
		{Type: "github.pull_request.changes_requested", TitleTemplate: "Pull request changes requested", Severity: SeverityInfo},
		{Type: "github.release.published", TitleTemplate: "Release published", Severity: SeverityInfo},
		{Type: "github.release.unpublished", TitleTemplate: "Release unpublished", Severity: SeverityInfo},
		{Type: "github.release.deleted", TitleTemplate: "Release deleted", Severity: SeverityInfo},
		{Type: "github.branch.created", TitleTemplate: "Branch created", Severity: SeverityInfo},
		{Type: "github.branch.deleted", TitleTemplate: "Branch deleted", Severity: SeverityInfo},
		{Type: "github.tag.created", TitleTemplate: "Tag created", Severity: SeverityInfo},
		{Type: "github.tag.deleted", TitleTemplate: "Tag deleted", Severity: SeverityInfo},
		{Type: "github.repo.forked", TitleTemplate: "Repository forked", Severity: SeverityInfo},
		{Type: "github.repo.created", TitleTemplate: "Repository created", Severity: SeverityInfo},
		{Type: "github.repo.deleted", TitleTemplate: "Repository deleted", Severity: SeverityInfo},
		{Type: "github.repo.archived", TitleTemplate: "Repository archived", Severity: SeverityInfo},
		{Type: "github.repo.unarchived", TitleTemplate: "Repository unarchived", Severity: SeverityInfo},
		{Type: "github.repo.publicized", TitleTemplate: "Repository publicized", Severity: SeverityInfo},
		{Type: "github.repo.privatized", TitleTemplate: "Repository privatized", Severity: SeverityInfo},
		{Type: "github.repo.renamed", TitleTemplate: "Repository renamed", Severity: SeverityInfo},
		{Type: "github.repo.transferred", TitleTemplate: "Repository transferred", Severity: SeverityInfo},
		{Type: "github.discussion.created", TitleTemplate: "Discussion created", Severity: SeverityInfo},
		{Type: "github.discussion.closed", TitleTemplate: "Discussion closed", Severity: SeverityInfo},
		{Type: "github.discussion.reopened", TitleTemplate: "Discussion reopened", Severity: SeverityInfo},
		{Type: "github.discussion.deleted", TitleTemplate: "Discussion deleted", Severity: SeverityInfo},
		{Type: "github.discussion.answered", TitleTemplate: "Discussion answered", Severity: SeverityInfo},
		{Type: "slack.app.mentioned", TitleTemplate: "App mentioned", Severity: SeverityInfo},
		{Type: "slack.message.posted", TitleTemplate: "Message posted", Severity: SeverityInfo},
		{Type: "slack.reaction.added", TitleTemplate: "Reaction added", Severity: SeverityInfo},
		{Type: "slack.reaction.removed", TitleTemplate: "Reaction removed", Severity: SeverityInfo},
		{Type: "slack.channel.created", TitleTemplate: "Channel created", Severity: SeverityInfo},
		{Type: "slack.channel.archived", TitleTemplate: "Channel archived", Severity: SeverityWarning},
		{Type: "slack.channel.unarchived", TitleTemplate: "Channel unarchived", Severity: SeverityInfo},
		{Type: "slack.channel.renamed", TitleTemplate: "Channel renamed", Severity: SeverityInfo},
		{Type: "slack.channel.deleted", TitleTemplate: "Channel deleted", Severity: SeverityWarning},
		{Type: "slack.member.joined", TitleTemplate: "Member joined", Severity: SeverityInfo},
		{Type: "slack.member.left", TitleTemplate: "Member left", Severity: SeverityInfo},
		{Type: "trello.card.created", TitleTemplate: "Card created", Severity: SeverityInfo},
		{Type: "trello.card.copied", TitleTemplate: "Card copied", Severity: SeverityInfo},
		{Type: "trello.card.updated", TitleTemplate: "Card updated", Severity: SeverityInfo},
		{Type: "trello.card.moved", TitleTemplate: "Card moved", Severity: SeverityInfo},
		{Type: "trello.card.archived", TitleTemplate: "Card archived", Severity: SeverityInfo},
		{Type: "trello.card.unarchived", TitleTemplate: "Card unarchived", Severity: SeverityInfo},
		{Type: "trello.card.deleted", TitleTemplate: "Card deleted", Severity: SeverityWarning},
		{Type: "trello.card.due_changed", TitleTemplate: "Card due date changed", Severity: SeverityInfo},
		{Type: "trello.comment.added", TitleTemplate: "Comment added", Severity: SeverityInfo},
		{Type: "trello.checklist.item_updated", TitleTemplate: "Checklist item updated", Severity: SeverityInfo},
		{Type: "trello.list.created", TitleTemplate: "List created", Severity: SeverityInfo},
		{Type: "trello.list.renamed", TitleTemplate: "List renamed", Severity: SeverityInfo},
		{Type: "trello.list.archived", TitleTemplate: "List archived", Severity: SeverityInfo},
		{Type: "trello.list.unarchived", TitleTemplate: "List unarchived", Severity: SeverityInfo},
		{Type: "trello.board.created", TitleTemplate: "Board created", Severity: SeverityInfo},
		{Type: "trello.board.renamed", TitleTemplate: "Board renamed", Severity: SeverityInfo},
		{Type: "trello.board.member_added", TitleTemplate: "Board member added", Severity: SeverityInfo},
		{Type: "trello.board.member_removed", TitleTemplate: "Board member removed", Severity: SeverityInfo},
	}
}

// Lookup returns the entry for type, or a generic fallback.
func (c *Catalog) Lookup(eventType string) TypeCatalogEntry {
	if e, ok := c.entries[eventType]; ok {
		return e
	}
	return TypeCatalogEntry{
		Type:          eventType,
		TitleTemplate: eventType,
		Severity:      SeverityInfo,
	}
}

// RenderTitle applies the catalog template with payload fields, preferring ingestTitle.
func (c *Catalog) RenderTitle(eventType, ingestTitle string, payload map[string]any) string {
	if strings.TrimSpace(ingestTitle) != "" {
		return ingestTitle
	}
	entry := c.Lookup(eventType)
	tmpl, err := template.New("title").Parse(entry.TitleTemplate)
	if err != nil {
		return entry.TitleTemplate
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, payload); err != nil {
		return entry.TitleTemplate
	}
	out := strings.TrimSpace(buf.String())
	if out == "" {
		return eventType
	}
	return out
}

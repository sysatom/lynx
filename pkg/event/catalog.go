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

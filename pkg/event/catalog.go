package event

import (
	"bytes"
	"strings"
	"text/template"
)

// Catalog resolves type → icon/title/severity.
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
		if e.Icon == "" {
			e.Icon = "event"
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
		{Type: "demo.ping", Icon: "ping", TitleTemplate: "Ping", Severity: SeverityInfo},
		{Type: "docker.container.created", Icon: "docker", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityInfo},
		{Type: "docker.container.started", Icon: "docker", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityInfo},
		{Type: "docker.container.died", Icon: "docker", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityWarning},
		{Type: "docker.container.oom_killed", Icon: "docker", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityError},
		{Type: "github.issue.opened", Icon: "github", TitleTemplate: "Issue opened", Severity: SeverityInfo},
		{Type: "github.issue.closed", Icon: "github", TitleTemplate: "Issue closed", Severity: SeverityInfo},
		{Type: "github.issue.reopened", Icon: "github", TitleTemplate: "Issue reopened", Severity: SeverityInfo},
		{Type: "github.repo.pushed", Icon: "github", TitleTemplate: "Pushed", Severity: SeverityInfo},
	}
}

// Lookup returns the entry for type, or a generic fallback.
func (c *Catalog) Lookup(eventType string) TypeCatalogEntry {
	if e, ok := c.entries[eventType]; ok {
		return e
	}
	return TypeCatalogEntry{
		Type:          eventType,
		Icon:          "event",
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

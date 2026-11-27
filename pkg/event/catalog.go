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
	return NewCatalog([]TypeCatalogEntry{
		{Type: "demo.ping", Icon: "ping", TitleTemplate: "Ping", Severity: SeverityInfo},
		{Type: "docker.container", Icon: "docker", TitleTemplate: "Container {{.Action}}: {{.Name}}", Severity: SeverityInfo},
		{Type: "github.issue", Icon: "github", TitleTemplate: "Issue #{{.Number}}: {{.Title}}", Severity: SeverityInfo},
		{Type: "github.push", Icon: "github", TitleTemplate: "Push to {{.Ref}}", Severity: SeverityInfo},
	})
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

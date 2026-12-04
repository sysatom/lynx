package pages

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// AuditPageData is the Audit log page model.
type AuditPageData struct {
	CSRFToken     string
	Action        string
	Result        string
	Rows          []AuditRow
	NextCursorAt  string
	NextCursorID  string
	HasMore       bool
	RetentionDays int
}

// AuditRowsData is the HTMX fragment for older audit rows.
type AuditRowsData struct {
	Action       string
	Result       string
	Rows         []AuditRow
	NextCursorAt string
	NextCursorID string
	HasMore      bool
}

// AuditRow is one security audit event.
type AuditRow struct {
	ID         string
	At         time.Time
	ActorID    string
	Action     string
	TargetType string
	TargetID   string
	TargetName string
	Result     string
	IP         string
	UserAgent  string
	Context    map[string]any
}

// AuditActions is the filter list of recorded actions.
func AuditActions() []string {
	return []string{
		"login",
		"totp.verify",
		"totp.setup",
		"token.create",
		"token.update",
		"token.delete",
		"pipeline.create",
		"pipeline.update",
		"pipeline.delete",
		"pipeline.enable",
		"pipeline.disable",
		"channel.create",
		"channel.update",
		"channel.delete",
	}
}

// AuditResults is the result filter list.
func AuditResults() []string {
	return []string{"success", "failure"}
}

// TargetLabel is a compact type/name or type/id for tests and plain-text use.
func (r AuditRow) TargetLabel() string {
	name := r.TargetRef()
	if r.TargetType == "" {
		return name
	}
	if name == "" {
		return r.TargetType
	}
	return r.TargetType + " " + name
}

// TargetRef is the specific target name, or the id when the name is empty.
func (r AuditRow) TargetRef() string {
	if r.TargetName != "" {
		return r.TargetName
	}
	return r.TargetID
}

// AuditResultLabel is the table-facing result, with a leading capital.
func AuditResultLabel(result string) string {
	switch strings.ToLower(strings.TrimSpace(result)) {
	case "failure":
		return "Failure"
	default:
		return "Success"
	}
}

// ShortUUID returns a compact form like "6d354a25…58fe" for a canonical
// 36-character UUID. Other values are returned unchanged with ok=false.
func ShortUUID(id string) (string, bool) {
	id = strings.TrimSpace(id)
	if _, err := uuid.Parse(id); err != nil || len(id) != 36 {
		return id, false
	}
	return id[:8] + "…" + id[len(id)-4:], true
}

// ContextLabel is a short, non-secret summary of context.
func (r AuditRow) ContextLabel() string {
	if len(r.Context) == 0 {
		return ""
	}
	parts := make([]string, 0, 3)
	for _, key := range []string{"method", "reason", "kind"} {
		if v, ok := r.Context[key]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" {
				parts = append(parts, key+"="+s)
			}
		}
	}
	return strings.Join(parts, " ")
}

// AuditRowsURL is the HTMX load-more endpoint with filters and cursor.
func AuditRowsURL(action, result, cursorAt, cursorID string) string {
	q := url.Values{}
	if action != "" {
		q.Set("action", action)
	}
	if result != "" {
		q.Set("result", result)
	}
	if cursorAt != "" {
		q.Set("cursor_time", cursorAt)
	}
	if cursorID != "" {
		q.Set("cursor_id", cursorID)
	}
	u := "/app/audit/rows"
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	return u
}

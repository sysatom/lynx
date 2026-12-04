package views

import (
	"fmt"
	"net/url"
	"strings"
	"time"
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

// TargetLabel is a compact type/name or type/id for the table.
func (r AuditRow) TargetLabel() string {
	name := r.TargetName
	if name == "" {
		name = r.TargetID
	}
	if r.TargetType == "" {
		return name
	}
	if name == "" {
		return r.TargetType
	}
	return r.TargetType + " " + name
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

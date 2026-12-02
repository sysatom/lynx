package gitea

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func recordToItem(r record, eventType string, occurred time.Time) event.IngestItem {
	prefix := "issue"
	if r.Kind == "pulls" {
		prefix = "pull"
	}
	action := typeAction(eventType)
	title := r.Title
	if title == "" {
		title = fmt.Sprintf("%s %s #%d", prefix, r.Repo, r.ID)
	}
	if action != "created" {
		title = actionTitle(action) + ": " + title
	}
	ext := fmt.Sprintf("%s:%s:%d", prefix, r.Repo, r.ID)
	if action != "created" {
		ext = fmt.Sprintf("%s:%s:%d:%s", prefix, r.Repo, r.ID, action)
	}
	return event.IngestItem{
		Source:     "gitea",
		ExternalID: ext,
		Type:       eventType,
		Payload:    r.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

func typeAction(eventType string) string {
	switch eventType {
	case TypeIssueClosed, TypePullRequestClosed:
		return "closed"
	case TypeIssueReopened, TypePullRequestReopened:
		return "reopened"
	case TypePullRequestMerged:
		return "merged"
	default:
		return "created"
	}
}

func actionTitle(action string) string {
	switch action {
	case "closed":
		return "Closed"
	case "reopened":
		return "Reopened"
	case "merged":
		return "Merged"
	default:
		return "Created"
	}
}

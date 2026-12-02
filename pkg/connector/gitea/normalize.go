package gitea

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func recordToItem(r record, fallback time.Time) event.IngestItem {
	occurred := r.CreatedAt
	if occurred.IsZero() {
		occurred = fallback
	}
	eventType := TypeIssueCreated
	prefix := "issue"
	if r.Kind == "pulls" {
		eventType = TypePullRequestCreated
		prefix = "pull"
	}
	title := r.Title
	if title == "" {
		title = fmt.Sprintf("%s %s #%d", prefix, r.Repo, r.ID)
	}
	return event.IngestItem{
		Source:     "gitea",
		ExternalID: fmt.Sprintf("%s:%s:%d", prefix, r.Repo, r.ID),
		Type:       eventType,
		Payload:    r.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

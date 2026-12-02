package drone

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func buildItem(b build, eventType string, occurred time.Time) event.IngestItem {
	action := "created"
	title := fmt.Sprintf("%s #%d", b.Repo, b.Number)
	switch eventType {
	case TypeBuildStarted:
		action = "started"
		title = "Started: " + title
	case TypeBuildSucceeded:
		action = "succeeded"
		title = "Succeeded: " + title
	case TypeBuildFailed:
		action = "failed"
		title = "Failed: " + title
	case TypeBuildErrored:
		action = "errored"
		title = "Errored: " + title
	case TypeBuildKilled:
		action = "killed"
		title = "Killed: " + title
	case TypeBuildSkipped:
		action = "skipped"
		title = "Skipped: " + title
	case TypeBuildDeclined:
		action = "declined"
		title = "Declined: " + title
	}
	return event.IngestItem{
		Source:     "drone",
		ExternalID: fmt.Sprintf("build:%s:%d:%s", b.Repo, b.ID, action),
		Type:       eventType,
		Payload:    b.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

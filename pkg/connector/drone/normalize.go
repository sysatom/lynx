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
	case TypeBuildSucceeded:
		action = "succeeded"
		title = "Succeeded: " + title
	case TypeBuildFailed:
		action = "failed"
		title = "Failed: " + title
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

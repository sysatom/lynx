package kanboard

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func taskToItem(t task, eventType string, occurred time.Time) event.IngestItem {
	action := "created"
	title := t.Title
	if title == "" {
		title = fmt.Sprintf("Task %d", t.ID)
	}
	switch eventType {
	case TypeTaskClosed:
		action = "closed"
		title = "Closed: " + title
	case TypeTaskReopened:
		action = "reopened"
		title = "Reopened: " + title
	}
	ext := fmt.Sprintf("task:%d", t.ID)
	if action != "created" {
		ext = fmt.Sprintf("task:%d:%s", t.ID, action)
	}
	return event.IngestItem{
		Source:     "kanboard",
		ExternalID: ext,
		Type:       eventType,
		Payload:    t.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

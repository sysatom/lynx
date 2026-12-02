package kanboard

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func taskToItem(t task, fallback time.Time) event.IngestItem {
	occurred := t.DateCreation
	if occurred.IsZero() {
		occurred = fallback
	}
	title := t.Title
	if title == "" {
		title = fmt.Sprintf("Task %d", t.ID)
	}
	return event.IngestItem{
		Source:     "kanboard",
		ExternalID: fmt.Sprintf("task:%d", t.ID),
		Type:       TypeTaskCreated,
		Payload:    t.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

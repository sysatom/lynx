package flowbot

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func runToItem(r run, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(r.Occurred, now)
	title := r.Name
	if title == "" {
		title = fmt.Sprintf("%s run %d", r.Kind, r.ID)
	}
	prefix := "pipeline-run:"
	if r.Kind == "workflow" {
		prefix = "workflow-run:"
	}
	return event.IngestItem{
		Source:     "flowbot",
		ExternalID: prefix + fmt.Sprintf("%d", r.ID),
		Type:       r.EventType,
		Payload:    r.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

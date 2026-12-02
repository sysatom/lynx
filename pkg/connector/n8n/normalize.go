package n8n

import (
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func executionToItem(ex execution, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(ex.Occurred, now)
	return event.IngestItem{
		Source:     "n8n",
		ExternalID: "execution:" + ex.ID,
		Type:       ex.EventType,
		Payload:    ex.Raw,
		Title:      "Execution " + ex.ID,
		OccurredAt: &occurred,
	}
}

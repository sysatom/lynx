package metube

import (
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func downloadToItem(d download, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(d.Timestamp, now)
	title := d.Title
	if title == "" {
		title = d.ID
	}
	return event.IngestItem{
		Source:     "metube",
		ExternalID: "download:" + d.Key,
		Type:       d.EventType,
		Payload:    d.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

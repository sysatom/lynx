package miniflux

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func entryToItem(e entry, fallback time.Time) event.IngestItem {
	occurred := e.PublishedAt
	if occurred.IsZero() {
		occurred = fallback
	}
	return event.IngestItem{
		Source:     "miniflux",
		ExternalID: fmt.Sprintf("entry:%d", e.ID),
		Type:       TypeEntryCreated,
		Payload:    e.Raw,
		Title:      e.Title,
		OccurredAt: &occurred,
	}
}

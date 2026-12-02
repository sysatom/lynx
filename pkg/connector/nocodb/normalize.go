package nocodb

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func recordToItem(r record, tableID string, fallback time.Time) event.IngestItem {
	occurred := r.CreatedAt
	if occurred.IsZero() {
		occurred = fallback
	}
	title := r.Title
	if title == "" {
		title = fmt.Sprintf("Record %s", r.ID)
	}
	return event.IngestItem{
		Source:     "nocodb",
		ExternalID: fmt.Sprintf("record:%s:%s", tableID, r.ID),
		Type:       TypeRecordCreated,
		Payload:    r.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

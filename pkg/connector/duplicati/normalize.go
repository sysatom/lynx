package duplicati

import (
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func backupToItem(b backup, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(b.Finished, now)
	if b.Failed && !b.ErrorDate.IsZero() {
		occurred = connector.OccurredOr(b.ErrorDate, occurred)
	}
	title := b.Name
	if title == "" {
		title = b.ID
	}
	typ := TypeBackupCompleted
	ext := "backup:" + b.ID + ":" + occurred.UTC().Format(time.RFC3339Nano)
	if b.Failed {
		typ = TypeBackupFailed
	}
	return event.IngestItem{
		Source:     "duplicati",
		ExternalID: ext,
		Type:       typ,
		Payload:    b.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

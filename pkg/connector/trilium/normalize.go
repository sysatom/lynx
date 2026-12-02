package trilium

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func noteToItem(n note, fallback time.Time) event.IngestItem {
	occurred := n.CreatedAt
	if occurred.IsZero() {
		occurred = fallback
	}
	title := n.Title
	if title == "" {
		title = fmt.Sprintf("Note %s", n.ID)
	}
	return event.IngestItem{
		Source:     "trilium",
		ExternalID: fmt.Sprintf("note:%s", n.ID),
		Type:       TypeNoteCreated,
		Payload:    n.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

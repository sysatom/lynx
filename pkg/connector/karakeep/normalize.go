package karakeep

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func bookmarkToItem(b bookmark, fallback time.Time) event.IngestItem {
	occurred := b.CreatedAt
	if occurred.IsZero() {
		occurred = fallback
	}
	title := b.Title
	if title == "" {
		title = fmt.Sprintf("Bookmark %s", b.ID)
	}
	return event.IngestItem{
		Source:     "karakeep",
		ExternalID: fmt.Sprintf("bookmark:%s", b.ID),
		Type:       TypeBookmarkCreated,
		Payload:    b.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

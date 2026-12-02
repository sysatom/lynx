package shiori

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func bookmarkToItem(b bookmark, fallback time.Time) event.IngestItem {
	occurred := b.Modified
	if occurred.IsZero() {
		occurred = fallback
	}
	title := b.Title
	if title == "" {
		title = b.URL
	}
	if title == "" {
		title = fmt.Sprintf("Bookmark %d", b.ID)
	}
	return event.IngestItem{
		Source:     "shiori",
		ExternalID: fmt.Sprintf("bookmark:%d", b.ID),
		Type:       TypeBookmarkCreated,
		Payload:    b.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

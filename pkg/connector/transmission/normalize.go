package transmission

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func torrentItem(t torrent, eventType string, occurred time.Time) event.IngestItem {
	action := "added"
	if eventType == TypeTorrentCompleted {
		action = "completed"
	}
	title := t.Name
	if title == "" {
		title = t.Hash
	}
	if action == "completed" {
		title = "Completed: " + title
	}
	return event.IngestItem{
		Source:     "transmission",
		ExternalID: fmt.Sprintf("torrent:%s:%s", t.Hash, action),
		Type:       eventType,
		Payload:    t.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

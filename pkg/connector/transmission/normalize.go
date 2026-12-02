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

// removedItem builds a removal event from the last known hash and
// name. The torrent is gone from the RPC list, so the payload is
// only that last known identity, not a fresh vendor record.
func removedItem(hash, name string, occurred time.Time) event.IngestItem {
	title := name
	if title == "" {
		title = hash
	}
	payload := []byte(fmt.Sprintf(`{"hashString":%q,"name":%q}`, hash, name))
	return event.IngestItem{
		Source:     "transmission",
		ExternalID: fmt.Sprintf("torrent:%s:removed", hash),
		Type:       TypeTorrentRemoved,
		Payload:    payload,
		Title:      "Removed: " + title,
		OccurredAt: &occurred,
	}
}

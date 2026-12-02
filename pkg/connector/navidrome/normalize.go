package navidrome

import (
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func albumToItem(a album, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(a.Created, now)
	title := a.Name
	if title == "" {
		title = a.ID
	}
	if a.Artist != "" && a.Name != "" {
		title = a.Artist + " – " + a.Name
	}
	return event.IngestItem{
		Source:     "navidrome",
		ExternalID: "album:" + a.ID,
		Type:       TypeAlbumAdded,
		Payload:    a.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

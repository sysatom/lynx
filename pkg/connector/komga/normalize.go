package komga

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func bookToItem(b book, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(b.Created, now)
	title := b.Title
	if title == "" {
		title = b.ID
	}
	if b.SeriesTitle != "" && b.Title != "" {
		title = fmt.Sprintf("%s: %s", b.SeriesTitle, b.Title)
	}
	return event.IngestItem{
		Source:     "komga",
		ExternalID: "book:" + b.ID,
		Type:       TypeBookCreated,
		Payload:    b.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

func seriesToItem(s series, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(s.Created, now)
	title := s.Title
	if title == "" {
		title = s.ID
	}
	return event.IngestItem{
		Source:     "komga",
		ExternalID: "series:" + s.ID,
		Type:       TypeSeriesCreated,
		Payload:    s.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

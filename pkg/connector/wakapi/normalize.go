package wakapi

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func summaryToItem(s summary, day time.Time) event.IngestItem {
	// The day is complete at the following midnight.
	occurred := day.AddDate(0, 0, 1)
	duration := s.Digital
	if duration == "" {
		total := time.Duration(s.TotalSeconds) * time.Second
		duration = fmt.Sprintf("%dh %dm", int(total.Hours()), int(total.Minutes())%60)
	}
	date := day.Format(dateLayout)
	return event.IngestItem{
		Source:     "wakapi",
		ExternalID: fmt.Sprintf("summary:%s", date),
		Type:       TypeDaySummarized,
		Payload:    s.Raw,
		Title:      fmt.Sprintf("Coding %s on %s", duration, date),
		OccurredAt: &occurred,
	}
}

package prometheus

import (
	"strconv"
	"time"

	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/event"
)

func alertToItem(a alert, typ string, now time.Time) event.IngestItem {
	occurred := connector.OccurredOr(a.ActiveAt, now)
	if typ == TypeAlertResolved {
		occurred = now
	}
	edge := strconv.FormatInt(occurred.Unix(), 10)
	suffix := "firing"
	if typ == TypeAlertResolved {
		suffix = "resolved"
	}
	return event.IngestItem{
		Source:     "prometheus",
		ExternalID: "alert:" + a.Key + ":" + suffix + ":" + edge,
		Type:       typ,
		Payload:    a.Raw,
		Title:      a.Name,
		OccurredAt: &occurred,
	}
}

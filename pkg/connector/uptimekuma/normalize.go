package uptimekuma

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func monitorItem(m monitor, eventType string, occurred time.Time) event.IngestItem {
	action := "recovered"
	state := "up"
	switch eventType {
	case TypeMonitorWentDown:
		action = "went_down"
		state = "down"
	case TypeMonitorEnteredMaintenance:
		action = "entered_maintenance"
		state = "in maintenance"
	case TypeMonitorLeftMaintenance:
		action = "left_maintenance"
		state = "out of maintenance"
	}
	name := m.Name
	if name == "" {
		name = "Monitor " + m.ID
	}
	title := name + " is " + state
	return event.IngestItem{
		Source: "uptimekuma",
		// Poll time keeps repeated down/recovery cycles distinct:
		// one monitor edges many times, unlike a one-shot transition.
		// Metrics have no heartbeat timestamp.
		ExternalID: fmt.Sprintf("monitor:%s:%s:%d", m.ID, action, occurred.Unix()),
		Type:       eventType,
		Payload:    m.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

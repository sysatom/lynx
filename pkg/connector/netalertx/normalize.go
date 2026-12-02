package netalertx

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func deviceItem(d device, eventType string, occurred time.Time) event.IngestItem {
	action := "connected"
	if eventType == TypeDeviceDisconnected {
		action = "disconnected"
	}
	name := d.Name
	if name == "" {
		name = d.MAC
	}
	title := fmt.Sprintf("%s %s", name, action)
	return event.IngestItem{
		Source: "netalertx",
		// The edge time keeps repeated connect/disconnect cycles
		// distinct: one device edges many times.
		ExternalID: fmt.Sprintf("device:%s:%s:%d", d.MAC, action, occurred.Unix()),
		Type:       eventType,
		Payload:    d.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

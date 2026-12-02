package fireflyiii

import (
	"fmt"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func transactionToItem(t transaction, fallback time.Time) event.IngestItem {
	occurred := t.CreatedAt
	if occurred.IsZero() {
		occurred = fallback
	}
	title := t.Description
	if title == "" {
		title = fmt.Sprintf("Transaction %d", t.ID)
	}
	return event.IngestItem{
		Source:     "fireflyiii",
		ExternalID: fmt.Sprintf("transaction:%d", t.ID),
		Type:       TypeTransactionCreated,
		Payload:    t.Raw,
		Title:      title,
		OccurredAt: &occurred,
	}
}

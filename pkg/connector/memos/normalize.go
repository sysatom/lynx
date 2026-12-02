package memos

import (
	"fmt"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/event"
)

func memoToItem(m memo, fallback time.Time) event.IngestItem {
	occurred := m.CreateTime
	if occurred.IsZero() {
		occurred = fallback
	}
	return event.IngestItem{
		Source:     "memos",
		ExternalID: fmt.Sprintf("memo:%s", m.Name),
		Type:       TypeMemoCreated,
		Payload:    m.Raw,
		Title:      memoTitle(m),
		OccurredAt: &occurred,
	}
}

func memoTitle(m memo) string {
	for line := range strings.SplitSeq(m.Content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 80 {
			return string(runes[:80])
		}
		return line
	}
	return "Memo " + m.Name
}

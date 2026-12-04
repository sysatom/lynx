package server

import (
	"testing"

	"github.com/sysatom/lynx/pkg/event"
)

func TestParseListEventsAPIQuery(t *testing.T) {
	limit, sev, err := parseListEventsAPIQuery("", "")
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if limit != listEventsAPIMax || sev != "" {
		t.Fatalf("default got limit=%d sev=%q", limit, sev)
	}

	limit, sev, err = parseListEventsAPIQuery("5", "warning")
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if limit != 5 || sev != event.SeverityWarning {
		t.Fatalf("valid got limit=%d sev=%q", limit, sev)
	}

	limit, _, err = parseListEventsAPIQuery("999", "")
	if err != nil {
		t.Fatalf("clamp: %v", err)
	}
	if limit != listEventsAPIMax {
		t.Fatalf("clamp got %d", limit)
	}

	if _, _, err = parseListEventsAPIQuery("0", ""); err == nil {
		t.Fatal("limit 0 should error")
	}
	if _, _, err = parseListEventsAPIQuery("abc", ""); err == nil {
		t.Fatal("limit abc should error")
	}
	if _, _, err = parseListEventsAPIQuery("", "fatal"); err == nil {
		t.Fatal("invalid severity should error")
	}
}

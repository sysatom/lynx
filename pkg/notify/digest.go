package notify

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// HeldItem is one deferred notification awaiting digest flush.
type HeldItem struct {
	ID        string
	ChannelID string
	Title     string
	Body      string
	Reason    string
	GroupKey  string
	CreatedAt time.Time
}

// DigestMessage builds a summary title and body for one channel's holds.
func DigestMessage(items []HeldItem) (title, body string) {
	if len(items) == 0 {
		return "Lynx digest", ""
	}
	type group struct {
		Title string
		Count int
	}
	byTitle := map[string]*group{}
	order := make([]string, 0)
	for _, it := range items {
		g, ok := byTitle[it.Title]
		if !ok {
			g = &group{Title: it.Title}
			byTitle[it.Title] = g
			order = append(order, it.Title)
		}
		g.Count++
	}
	sort.Strings(order)
	title = fmt.Sprintf("Lynx digest (%d)", len(items))
	lines := make([]string, 0, 1+len(order))
	lines = append(lines, fmt.Sprintf("%d notifications held:", len(items)))
	for _, t := range order {
		g := byTitle[t]
		if g.Count == 1 {
			lines = append(lines, "- "+g.Title)
		} else {
			lines = append(lines, fmt.Sprintf("- [%d] %s", g.Count, g.Title))
		}
	}
	return title, strings.Join(lines, "\n")
}

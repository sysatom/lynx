package views

import (
	"strings"
	"time"
)

type GitHubConnectionData struct {
	Enabled       bool
	Linked        bool
	Login         string
	Name          string
	ProfileURL    string
	LinkedAt      time.Time
	IdentityError string
}

// AppCategory is one category filter of the Apps page.
type AppCategory struct {
	Key   string
	Label string
}

// AppCard is one entry of the Apps catalog: a built-in connector, the
// GitHub connection, or an exporter registered through ingest.
type AppCard struct {
	Key         string
	Name        string
	Description string
	Category    string
	Source      string
	Kind        string
	Connected   bool
	StatusLabel string
	StatusClass string
	Detail      string
	DetailLabel string
	DetailAt    time.Time
	Error       string
	EventsURL   string
	Setup       string
	SetupNote   string
	GitHub      GitHubConnectionData
}

// SearchText is the lowercase text the Apps page filter matches
// against: display name, catalog key, and description.
func (c AppCard) SearchText() string {
	return strings.ToLower(c.Name + " " + c.Key + " " + c.Description)
}

// AppsPageData is the Apps catalog page model.
type AppsPageData struct {
	CSRFToken      string
	ConnectedCount int
	TokenCount     int
	Categories     []AppCategory
	Connected      []AppCard
	Available      []AppCard
}

// SafeGitHubProfileURL returns u only when it is an https GitHub profile URL.
func SafeGitHubProfileURL(u string) string {
	if strings.HasPrefix(u, "https://github.com/") || strings.HasPrefix(u, "https://www.github.com/") {
		return u
	}
	return ""
}

package views

import (
	"net/url"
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

type SlackConnectionData struct {
	Enabled       bool
	Linked        bool
	TeamID        string
	TeamName      string
	TeamURL       string
	LinkedAt      time.Time
	IdentityError string
}

type TrelloConnectionData struct {
	Enabled       bool
	Linked        bool
	MemberID      string
	Username      string
	FullName      string
	ProfileURL    string
	BoardHooks    int
	LinkedAt      time.Time
	IdentityError string
}

// AppCategory is one category filter of the Apps page.
type AppCategory struct {
	Key   string
	Label string
}

// AppCard is one entry of the Apps catalog: a built-in connector, or a GitHub, Slack,
// or Trello OAuth connection, or an exporter registered through ingest.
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
	Slack       SlackConnectionData
	Trello      TrelloConnectionData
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

// SafeSlackWorkspaceURL returns u only when it is an https Slack workspace URL.
func SafeSlackWorkspaceURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.User != nil || parsed.Scheme != "https" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	switch {
	case host == "app.slack.com":
		if strings.HasPrefix(parsed.EscapedPath(), "/client/") {
			return u
		}
	case host != "slack.com" && host != "api.slack.com" && host != "hooks.slack.com" && strings.HasSuffix(host, ".slack.com"):
		return u
	}
	return ""
}

func slackWorkspaceLabel(d SlackConnectionData) string {
	if name := strings.TrimSpace(d.TeamName); name != "" {
		return name
	}
	return strings.TrimSpace(d.TeamID)
}

// SafeTrelloProfileURL returns u only when it is an https Trello profile URL.
func SafeTrelloProfileURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "https://trello.com/") || strings.HasPrefix(u, "https://www.trello.com/") {
		return u
	}
	return ""
}

func trelloAccountLabel(d TrelloConnectionData) string {
	if name := strings.TrimSpace(d.FullName); name != "" {
		return name
	}
	if user := strings.TrimSpace(d.Username); user != "" {
		return "@" + user
	}
	return strings.TrimSpace(d.MemberID)
}

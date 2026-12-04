package pages

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAppsPage_ShowsGitHubSetupWhenIntegrationOff(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token",
		Available: []AppCard{{
			Key: "github", Name: "GitHub", Description: "Repository events through webhooks.", Category: "developer",
			Source: "github", Kind: "github", StatusLabel: "Disabled", StatusClass: "app-status is-muted",
			Detail: "Not configured in lynx.yaml.", Setup: "  github:\n    enabled: true",
			GitHub: GitHubConnectionData{},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<title>Apps · Lynx</title>`)
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/apps">Apps</a>`)
	require.Contains(t, html, "Disabled")
	require.Contains(t, html, `data-app-name="GitHub"`)
	require.Contains(t, html, ">Setup</button>")
	require.NotContains(t, html, ">Connect</a>")
	require.NotContains(t, html, ">Unlink</button>")
	require.NotContains(t, html, "access_token")
	require.NotContains(t, html, "Bearer ")
}

func TestAppsPage_ShowsGitHubConnectWhenEnabledAndUnlinked(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token",
		Available: []AppCard{{
			Key: "github", Name: "GitHub", Description: "Repository events through webhooks.", Category: "developer",
			Source: "github", Kind: "github", StatusLabel: "Not connected", StatusClass: "app-status is-starting",
			GitHub: GitHubConnectionData{Enabled: true},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/api/v1/oauth/github/start">Connect</a>`)
	require.Contains(t, html, "Not connected")
	require.NotContains(t, html, ">Reconnect</a>")
	require.NotContains(t, html, ">Unlink</button>")
	require.NotContains(t, html, "access_token")
}

func TestAppsPage_ShowsLinkedGitHubWithoutToken(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token", ConnectedCount: 1,
		Connected: []AppCard{{
			Key: "github", Name: "GitHub", Description: "Repository events through webhooks.", Category: "developer",
			Source: "github", Kind: "github", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
			EventsURL: "/app/events?source=github",
			GitHub: GitHubConnectionData{
				Enabled: true, Linked: true, Login: "octocat", Name: "The Octocat",
				ProfileURL: "https://github.com/octocat",
			},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Connected")
	require.Contains(t, html, "@octocat")
	require.Contains(t, html, "The Octocat")
	require.Contains(t, html, `href="https://github.com/octocat"`)
	require.Contains(t, html, `href="/app/events?source=github">Events</a>`)
	require.Contains(t, html, ">Reconnect</a>")
	require.Contains(t, html, `onclick="lynxUnlinkGitHub(this)"`)
	require.Contains(t, html, ">Unlink</button>")
	require.Contains(t, html, `data-github-login="octocat"`)
	require.NotContains(t, html, "access_token")
	require.NotContains(t, html, "refresh_token")
	require.NotContains(t, html, "Bearer ")
	require.NotContains(t, html, "gho_")
}

func TestAppsPage_RendersCatalogCardsAndTokenBanner(t *testing.T) {
	lastSuccess := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token", ConnectedCount: 2, TokenCount: 3,
		Categories: []AppCategory{{Key: "reading", Label: "Reading & Notes"}, {Key: "api", Label: "API & Exporters"}},
		Connected: []AppCard{
			{
				Key: "miniflux", Name: "Miniflux", Description: "New feed entries from Miniflux.", Category: "reading",
				Source: "miniflux", Kind: "connector", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
				DetailLabel: "Last success", DetailAt: lastSuccess, EventsURL: "/app/events?source=miniflux",
				Setup: "  miniflux:\n    enabled: true",
			},
			{
				Key: "docker", Name: "Docker exporter", Description: "Container events from the Docker exporter CLI.", Category: "api",
				Source: "docker", Kind: "exporter", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
				DetailLabel: "Last alive", DetailAt: lastSuccess, EventsURL: "/app/events?source=docker",
			},
		},
		Available: []AppCard{{
			Key: "gitea", Name: "Gitea", Description: "Issue and pull request events from Gitea repositories.", Category: "developer",
			Source: "gitea", Kind: "connector", StatusLabel: "Not configured", StatusClass: "app-status is-muted",
			Setup: "  gitea:\n    enabled: true",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "2 connected")
	require.Contains(t, html, "API tokens")
	require.Contains(t, html, "3 issued")
	require.Contains(t, html, `href="/app/auth">Manage tokens</a>`)
	require.Contains(t, html, `id="apps-search-input"`)
	require.Contains(t, html, `class="page-header-row apps-page-header"`)
	require.Contains(t, html, `class="apps-header-aside"`)
	require.Contains(t, html, `data-apps-category="reading"`)
	require.Contains(t, html, `--source-icon:url(/static/img/sources/miniflux.svg)`)
	require.Contains(t, html, `--source-brand:#33995E`)
	require.Contains(t, html, `href="/app/events?source=miniflux">Events</a>`)
	require.Contains(t, html, `href="/app/events?source=docker">Events</a>`)
	require.Contains(t, html, ">Configure</button>")
	require.Contains(t, html, `data-setup-connected="true"`)
	require.Contains(t, html, `class="app-card-time"`)
	require.Contains(t, html, `data-category="developer"`)
	require.Contains(t, html, `data-app-name="Gitea"`)
	require.Contains(t, html, ">Setup</button>")
	require.Contains(t, html, `id="app-setup-dialog"`)
	require.Contains(t, html, "/static/js/apps.js")
	require.NotContains(t, html, `data-app-name="Docker exporter"`)
}

func TestSafeGitHubProfileURL(t *testing.T) {
	require.Equal(t, "https://github.com/octocat", SafeGitHubProfileURL("https://github.com/octocat"))
	require.Empty(t, SafeGitHubProfileURL("javascript:alert(1)"))
	require.Empty(t, SafeGitHubProfileURL("https://evil.example/github.com/octocat"))
}

func TestAppsPage_ShowsSlackConnectWhenEnabledAndUnlinked(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token",
		Available: []AppCard{{
			Key: "slack", Name: "Slack", Description: "Workspace events through the Events API.", Category: "automation",
			Source: "slack", Kind: "slack", StatusLabel: "Not connected", StatusClass: "app-status is-starting",
			Slack: SlackConnectionData{Enabled: true},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/api/v1/oauth/slack/start">Connect</a>`)
	require.Contains(t, html, "Not connected")
	require.NotContains(t, html, ">Reconnect</a>")
	require.NotContains(t, html, ">Unlink</button>")
}

func TestAppsPage_ShowsLinkedSlackWithoutToken(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token", ConnectedCount: 1,
		Connected: []AppCard{{
			Key: "slack", Name: "Slack", Description: "Workspace events through the Events API.", Category: "automation",
			Source: "slack", Kind: "slack", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
			EventsURL: "/app/events?source=slack",
			Slack: SlackConnectionData{
				Enabled: true, Linked: true, TeamID: "T9TEAM", TeamName: "Homelab",
				TeamURL: "https://homelab.slack.com/",
			},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Connected")
	require.Contains(t, html, "Homelab")
	require.Contains(t, html, `href="https://homelab.slack.com/"`)
	require.Contains(t, html, `href="/app/events?source=slack">Events</a>`)
	require.Contains(t, html, ">Reconnect</a>")
	require.Contains(t, html, `onclick="lynxUnlinkSlack(this)"`)
	require.Contains(t, html, ">Unlink</button>")
	require.NotContains(t, html, "xoxb-")
	require.NotContains(t, html, "access_token")
}

func TestSafeSlackWorkspaceURL(t *testing.T) {
	require.Equal(t, "https://homelab.slack.com/", SafeSlackWorkspaceURL("https://homelab.slack.com/"))
	require.Equal(t, "https://app.slack.com/client/T9TEAM", SafeSlackWorkspaceURL("https://app.slack.com/client/T9TEAM"))
	require.Empty(t, SafeSlackWorkspaceURL("https://api.slack.com/api/auth.test"))
	require.Empty(t, SafeSlackWorkspaceURL("http://homelab.slack.com/"))
	require.Empty(t, SafeSlackWorkspaceURL("https://evil.example/"))
	require.Empty(t, SafeSlackWorkspaceURL("https://user:pass@homelab.slack.com/"))
}

func TestAppsPage_ShowsTrelloConnectWhenEnabledAndUnlinked(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token",
		Available: []AppCard{{
			Key: "trello", Name: "Trello", Description: "Board events through webhooks.", Category: "automation",
			Source: "trello", Kind: "trello", StatusLabel: "Not connected", StatusClass: "app-status is-starting",
			Trello: TrelloConnectionData{Enabled: true},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/api/v1/oauth/trello/start">Connect</a>`)
	require.Contains(t, html, "Not connected")
	require.NotContains(t, html, ">Reconnect</a>")
	require.NotContains(t, html, ">Unlink</button>")
}

func TestAppsPage_ShowsLinkedTrelloWithoutToken(t *testing.T) {
	var buf bytes.Buffer
	page := AppsPage(AppsPageData{
		CSRFToken: "csrf-token", ConnectedCount: 1,
		Connected: []AppCard{{
			Key: "trello", Name: "Trello", Description: "Board events through webhooks.", Category: "automation",
			Source: "trello", Kind: "trello", Connected: true, StatusLabel: "Connected", StatusClass: "app-status is-connected",
			EventsURL: "/app/events?source=trello",
			Trello: TrelloConnectionData{
				Enabled: true, Linked: true, Username: "robin", FullName: "Robin",
				ProfileURL: "https://trello.com/u/robin",
			},
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Connected")
	require.Contains(t, html, "Robin")
	require.Contains(t, html, `href="https://trello.com/u/robin"`)
	require.Contains(t, html, `href="/app/events?source=trello">Events</a>`)
	require.Contains(t, html, ">Reconnect</a>")
	require.Contains(t, html, `onclick="lynxUnlinkTrello(this)"`)
	require.Contains(t, html, ">Unlink</button>")
	require.NotContains(t, html, "oauth_token")
	require.NotContains(t, html, "access_token")
}

func TestSafeTrelloProfileURL(t *testing.T) {
	require.Equal(t, "https://trello.com/u/robin", SafeTrelloProfileURL("https://trello.com/u/robin"))
	require.Empty(t, SafeTrelloProfileURL("http://trello.com/u/robin"))
	require.Empty(t, SafeTrelloProfileURL("https://evil.example/"))
}

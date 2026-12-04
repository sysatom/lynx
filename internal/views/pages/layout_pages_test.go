package pages

import (
	"bytes"
	"context"
	"github.com/sysatom/lynx/internal/views/layout"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLayout_ShowsLogoutOnlyWhenAuthenticated(t *testing.T) {
	var anon bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &anon))
	require.NotContains(t, anon.String(), "Log out")
	require.NotContains(t, anon.String(), "lynxLogout")
	require.NotContains(t, anon.String(), `class="site-header`)
	require.NotContains(t, anon.String(), `href="/app/events"`)

	var authed bytes.Buffer
	require.NoError(t, HealthPage(HealthPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &authed))
	require.Contains(t, authed.String(), `class="site-header`)
	require.Contains(t, authed.String(), "Log out")
	require.Contains(t, authed.String(), "lynxLogout")
	require.Contains(t, authed.String(), "/static/js/app.js")
}

func TestLayout_UsesLocalAssetsOnlyAndMarksCurrentNav(t *testing.T) {
	var buf bytes.Buffer
	page := EventsPage(EventsPageData{CSRFToken: "csrf-token"})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/static/css/app.css"`)
	require.NotContains(t, html, "cdn.jsdelivr.net")
	require.NotContains(t, html, "cdn.tailwindcss.com")
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/events"`)
	require.Contains(t, html, `href="/app/apps">Apps</a>`)
	require.Contains(t, html, `href="/app/audit">Audit</a>`)
	require.NotContains(t, html, `href="/app/auth">Tokens</a>`)
	require.NotContains(t, html, `href="/app/oauth">OAuth</a>`)
	require.NotContains(t, html, `class="nav-link" href="/app/about"`)
	require.NotContains(t, html, `class="nav-link is-active" aria-current="page" href="/app/about"`)
	// About stays reachable from the footer, not the primary nav.
	require.Contains(t, html, `<a href="/app/about">About</a>`)
	require.Contains(t, html, `<a href="/app/audit">Audit</a>`)
	require.Contains(t, html, `class="site-footer-tagline"`)
	require.Contains(t, html, `class="site-footer-links" aria-label="Footer"`)
	require.Less(t, strings.Index(html, `class="site-footer-links"`), strings.Index(html, `<a href="/app/about">About</a>`))
	require.Greater(t, strings.Index(html, `class="site-footer-links"`), strings.Index(html, `class="site-footer-tagline"`))
}

func TestLayout_RendersThemeToggleOnAnonymousAndAuthenticatedPages(t *testing.T) {
	var anon bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &anon))
	anonHTML := anon.String()
	require.Contains(t, anonHTML, `data-theme-toggle`)
	require.Contains(t, anonHTML, `aria-label="Toggle light and dark appearance"`)
	require.Contains(t, anonHTML, `data-tip="Toggle light and dark appearance"`)
	require.Contains(t, anonHTML, "theme-toggle-corner")
	require.Contains(t, anonHTML, "lynx-theme")
	require.Contains(t, anonHTML, "/static/js/app.js")
	require.NotContains(t, anonHTML, "theme-toggle-label")
	require.NotContains(t, anonHTML, "Log out")
	require.NotContains(t, anonHTML, `class="site-header`)

	var authed bytes.Buffer
	require.NoError(t, HealthPage(HealthPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &authed))
	authedHTML := authed.String()
	require.Contains(t, authedHTML, `data-theme-toggle`)
	require.Contains(t, authedHTML, `aria-label="Toggle light and dark appearance"`)
	require.Contains(t, authedHTML, `data-tip="Toggle light and dark appearance"`)
	require.NotContains(t, authedHTML, "theme-toggle-corner")
	require.NotContains(t, authedHTML, "theme-toggle-label")
	require.Contains(t, authedHTML, "Log out")
	require.Contains(t, authedHTML, "site-header-actions")
	require.Contains(t, authedHTML, "site-header-rule")
	require.Contains(t, authedHTML, "site-logout-icon")
	require.Contains(t, authedHTML, `id="site-primary-nav"`)
	require.Contains(t, authedHTML, `class="site-nav-toggle"`)
	require.Contains(t, authedHTML, `aria-controls="site-primary-nav"`)
	require.Contains(t, authedHTML, `aria-label="Open menu"`)
}

func TestLayout_UsesLocalFaviconAndTuftedLMark(t *testing.T) {
	var anon bytes.Buffer
	require.NoError(t, LoginPage("", false).Render(context.Background(), &anon))
	anonHTML := anon.String()
	require.Contains(t, anonHTML, `href="/static/img/favicon.svg"`)
	require.Contains(t, anonHTML, `M2.4 2.2 9.8 7.2v9.6h8.8v3.8H5.8V7.2Z`)
	require.NotContains(t, anonHTML, "data:image/svg+xml")
	require.NotContains(t, anonHTML, "M2.5 12h4l2.5-6.5")

	var authed bytes.Buffer
	require.NoError(t, EventsPage(EventsPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &authed))
	authedHTML := authed.String()
	require.Contains(t, authedHTML, `href="/static/img/favicon.svg"`)
	require.Contains(t, authedHTML, `M2.4 2.2 9.8 7.2v9.6h8.8v3.8H5.8V7.2Z`)
	require.NotContains(t, authedHTML, "data:image/svg+xml")
	require.NotContains(t, authedHTML, "M2.5 12h4l2.5-6.5")
}

func TestLayout_NotificationsUnreadBadgeOnly(t *testing.T) {
	var hidden bytes.Buffer
	require.NoError(t, HealthPage(HealthPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &hidden))
	hiddenHTML := hidden.String()
	require.Contains(t, hiddenHTML, `data-nav="notifications"`)
	require.NotContains(t, hiddenHTML, `class="nav-unread"`)
	require.NotContains(t, hiddenHTML, "Notifications,")
	require.Contains(t, hiddenHTML, `href="/app/notifications" data-nav="notifications">Notifications</a>`)
	require.NotContains(t, hiddenHTML, `data-nav="events"`)
	require.NotContains(t, hiddenHTML, `data-nav="stats"`)
	require.NotContains(t, hiddenHTML, `data-nav="pipelines"`)
	require.NotContains(t, hiddenHTML, `data-nav="health"`)
	require.NotContains(t, hiddenHTML, `data-nav="apps"`)
	require.NotContains(t, hiddenHTML, `data-nav="audit"`)

	var buf bytes.Buffer
	ctx := layout.WithUnreadNotifications(context.Background(), 3)
	require.NoError(t, EventsPage(EventsPageData{CSRFToken: "csrf-token"}).Render(ctx, &buf))
	html := buf.String()
	require.Contains(t, html, `data-nav="notifications"`)
	require.Contains(t, html, `aria-label="Notifications, 3 unread"`)
	require.Contains(t, html, `<span class="nav-unread" aria-hidden="true">3</span>`)
	// The badge appears only once: on Notifications, not on Events or other items.
	require.Equal(t, 1, strings.Count(html, `class="nav-unread"`))
	require.Equal(t, 1, strings.Count(html, "3 unread"))
	require.Contains(t, html, `class="nav-link is-active" aria-current="page" href="/app/events"`)
	require.NotContains(t, html, `aria-label="Events`)
	require.Less(t, strings.Index(html, `href="/app/notifications"`), strings.Index(html, `class="nav-unread"`))
	require.Greater(t, strings.Index(html, `href="/app/health"`), strings.Index(html, `class="nav-unread"`))

	var capped bytes.Buffer
	ctx = layout.WithUnreadNotifications(context.Background(), 100)
	require.NoError(t, HealthPage(HealthPageData{CSRFToken: "csrf-token"}).Render(ctx, &capped))
	cappedHTML := capped.String()
	require.Contains(t, cappedHTML, `aria-label="Notifications, 99 or more unread"`)
	require.Contains(t, cappedHTML, `<span class="nav-unread" aria-hidden="true">99+</span>`)
	require.Equal(t, 1, strings.Count(cappedHTML, `class="nav-unread"`))
}

func TestNavNotificationsLabel(t *testing.T) {
	require.Equal(t, "Notifications", layout.NavNotificationsLabel(0))
	require.Equal(t, "Notifications, 1 unread", layout.NavNotificationsLabel(1))
	require.Equal(t, "Notifications, 3 unread", layout.NavNotificationsLabel(3))
	require.Equal(t, "Notifications, 99 or more unread", layout.NavNotificationsLabel(100))
	require.Equal(t, "99+", layout.NavUnreadText(100))
	require.Equal(t, "1", layout.NavUnreadText(1))
}

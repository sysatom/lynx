package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDeliveryRulesStatus(t *testing.T) {
	require.Equal(t, "Quiet hours off · Storm off", DeliveryRulesStatus(NotifySettingsView{}))
	require.Equal(t, "Quiet hours off · Storm on", DeliveryRulesStatus(NotifySettingsView{StormEnabled: true}))
	require.Equal(t, "Quiet hours on · Storm on · 3 held", DeliveryRulesStatus(NotifySettingsView{
		QuietEnabled: true, StormEnabled: true, HeldCount: 3,
	}))
}

func TestNotificationsPage_ShowsChannelManagement(t *testing.T) {
	var empty bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{CSRFToken: "csrf-token"}).Render(context.Background(), &empty))
	emptyHTML := empty.String()
	require.Contains(t, emptyHTML, "No channels yet")
	require.Contains(t, emptyHTML, "No notifications yet")
	require.Contains(t, emptyHTML, "Add a notify step to a pipeline")
	require.Contains(t, emptyHTML, `onclick="lynxOpenCreateChannel()"`)
	require.Contains(t, emptyHTML, `id="delivery-rules-heading"`)
	require.Contains(t, emptyHTML, `id="notify-settings-form"`)
	require.Contains(t, emptyHTML, `id="notify-quiet-enabled"`)
	require.Contains(t, emptyHTML, `id="notify-storm-enabled"`)
	require.Contains(t, emptyHTML, `class="card settings-disclosure"`)
	require.NotContains(t, emptyHTML, `<details class="card settings-disclosure" open`)
	require.Contains(t, emptyHTML, "settings-disclosure-chevron")
	require.Contains(t, emptyHTML, "Quiet hours: Off")
	require.Contains(t, emptyHTML, "Storm suppression: Off")
	require.Contains(t, emptyHTML, `class="empty-state notices-empty"`)
	require.NotContains(t, emptyHTML, "Notices from those runs will show up here.")
	require.Less(t, strings.Index(emptyHTML, `id="channels-heading"`), strings.Index(emptyHTML, `id="notices-heading"`))
	require.Less(t, strings.Index(emptyHTML, `id="notices-heading"`), strings.Index(emptyHTML, `id="delivery-rules-heading"`))
	require.Contains(t, emptyHTML, `id="channel-dialog"`)
	require.Contains(t, emptyHTML, `id="channel-test"`)
	require.Contains(t, emptyHTML, `id="channel-form-ok"`)
	require.Contains(t, emptyHTML, `onclick="lynxTestChannel()"`)
	require.Contains(t, emptyHTML, `value="inapp"`)
	require.Contains(t, emptyHTML, `value="webhook"`)
	require.Contains(t, emptyHTML, `value="ntfy"`)
	require.Contains(t, emptyHTML, `value="email"`)
	require.Contains(t, emptyHTML, "/static/js/notifications.js")

	var buf bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{
		CSRFToken: "csrf-token",
		Channels: []NotifyChannelRow{{
			ID: "ch-1", Name: "alerts", Kind: "ntfy",
			Summary: "ops @ https://ntfy.sh", ConfigJSON: `{"url":"https://ntfy.sh","topic":"ops"}`,
			Enabled: true,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "alerts")
	require.Contains(t, html, "ops @ https://ntfy.sh")
	require.Contains(t, html, `data-channel-id="ch-1"`)
	require.Contains(t, html, `onclick="lynxEditChannel(this)"`)
	require.Contains(t, html, `onclick="lynxTestSavedChannel(this)"`)
	require.Contains(t, html, `onclick="lynxDeleteChannel(this)"`)
	require.Contains(t, html, `class="row-menu"`)
	require.Contains(t, html, `aria-label="More actions for alerts"`)
	require.Contains(t, html, `class="badge badge-muted kind-badge"`)
	require.Contains(t, html, `id="channel-list-status"`)
	require.NotContains(t, html, "No channels yet")
}

func TestNotificationsPage_ShowsNewBadgeAndMarkRead(t *testing.T) {
	created := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{
		CSRFToken:   "csrf-token",
		UnreadCount: 1,
		Rows: []NotificationRow{{
			ID: "n-1", Title: "Disk full", Body: "sda1 95%", Read: false, CreatedAt: created,
		}, {
			ID: "n-2", Title: "Recovered", Body: "ok", Read: true, CreatedAt: created,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `data-notification-id="n-1"`)
	require.Contains(t, html, "badge badge-new")
	require.Contains(t, html, `onclick="lynxMarkNotificationRead(this)"`)
	require.Contains(t, html, `id="mark-all-read"`)
	require.Contains(t, html, "Disk full")
	require.Contains(t, html, "Recovered")
	require.Contains(t, html, "notice-item is-unread")
}

func TestNotificationsPage_HidesReadControlsWhenAllRead(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, NotificationsPage(NotificationsPageData{
		Rows: []NotificationRow{{
			ID: "n-2", Title: "Recovered", Body: "ok", Read: true,
		}},
	}).Render(context.Background(), &buf))
	html := buf.String()
	require.NotContains(t, html, "badge badge-new")
	require.NotContains(t, html, `id="mark-all-read"`)
	require.NotContains(t, html, "Mark as read")
}

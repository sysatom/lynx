package views

import (
	"fmt"
	"time"
)

// NotificationRow is one in-app notification.
type NotificationRow struct {
	ID        string
	Title     string
	Body      string
	Read      bool
	CreatedAt time.Time
}

// NotifyChannelRow is a delivery channel shown on the notifications page.
type NotifyChannelRow struct {
	ID          string
	Name        string
	Kind        string
	Summary     string
	ConfigJSON  string
	Enabled     bool
	HasPassword bool
}

// NotifySettingsView is the delivery-rules form on the notifications page.
type NotifySettingsView struct {
	QuietEnabled   bool
	QuietStart     string
	QuietEnd       string
	Timezone       string
	StormEnabled   bool
	StormWindowSec int
	StormMax       int
	HeldCount      int
}

// DeliveryRulesStatus is the terse collapsed-row summary for Delivery rules.
func DeliveryRulesStatus(s NotifySettingsView) string {
	quiet := "Quiet hours off"
	if s.QuietEnabled {
		quiet = "Quiet hours on"
	}
	storm := "Storm off"
	if s.StormEnabled {
		storm = "Storm on"
	}
	if s.HeldCount > 0 {
		return fmt.Sprintf("%s · %s · %d held", quiet, storm, s.HeldCount)
	}
	return quiet + " · " + storm
}

// NotificationsPageData is the notifications page model.
type NotificationsPageData struct {
	CSRFToken   string
	Channels    []NotifyChannelRow
	Rows        []NotificationRow
	UnreadCount int
	Settings    NotifySettingsView
}

// NotifyKindLabel is a short display label for a channel kind.
func NotifyKindLabel(kind string) string {
	switch kind {
	case "inapp":
		return "In-app"
	case "webhook":
		return "Webhook"
	case "ntfy":
		return "ntfy"
	case "email":
		return "Email"
	default:
		return kind
	}
}

// Package layout is the shared HTML shell for Lynx panel pages.
package layout

import (
	"context"
	"fmt"
)

type unreadNotificationsKey struct{}

// WithUnreadNotifications attaches the unread in-app notice count for
// the shared layout badge. Zero hides the badge.
func WithUnreadNotifications(ctx context.Context, n int) context.Context {
	if n < 0 {
		n = 0
	}
	return context.WithValue(ctx, unreadNotificationsKey{}, n)
}

// UnreadNotificationsFromContext returns the unread in-app notice
// count, or 0 when none was attached.
func UnreadNotificationsFromContext(ctx context.Context) int {
	n, _ := ctx.Value(unreadNotificationsKey{}).(int)
	if n < 0 {
		return 0
	}
	return n
}

// NavNotificationsLabel is the accessible name for the Notifications
// nav item when a badge is shown.
func NavNotificationsLabel(unread int) string {
	switch {
	case unread <= 0:
		return "Notifications"
	case unread == 1:
		return "Notifications, 1 unread"
	case unread > 99:
		return "Notifications, 99 or more unread"
	default:
		return fmt.Sprintf("Notifications, %d unread", unread)
	}
}

// NavUnreadText is the visible badge text. Counts above 99 render as 99+.
func NavUnreadText(unread int) string {
	if unread > 99 {
		return "99+"
	}
	if unread < 1 {
		return ""
	}
	return fmt.Sprintf("%d", unread)
}

# In-app notifications can be marked read

## Why

The Notification row already had a `read` field defaulting to false, and the
Notifications page showed a New badge for unread notices, but nothing set
`read` to true. Opening the list did not change state, so the badge could
never go away.

## Decision

Add `MarkNotificationRead` and `MarkAllNotificationsRead` in the store,
exposed as `POST /api/v1/notifications/:id/read` and
`POST /api/v1/notifications/read-all` (session + CSRF, same shape as
marking an Event read). The notice list shows Mark as read on unread items
and Mark all as read when any are unread. After a successful request the
page hides the New badge and actions without a reload; the flag is stored
on the Notification row.

Visiting the page alone does not mark notices read, so New is still
visible when the operator first looks at the list.

## Gave up

Auto-marking every visible notice on page load. That would make the badge
disappear before it was useful.

## How we know

View tests assert unread rows render the New badge, item id, and both mark
actions, and that a fully-read list has none of those controls.

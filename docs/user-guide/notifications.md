# Notifications

The Notifications page has two sections: delivery channels, and in-app
notices produced by pipeline `notify` actions (including the implicit
in-app path when a step has no channel).

## Channels

Lynx delivers to four kinds:

| Kind | Config |
|------|--------|
| `inapp` | No URL; deliveries appear as notices on this page |
| `webhook` | `url` — JSON `{"title","body"}` POST |
| `ntfy` | `url` and `topic` |
| `email` | `smtp`, `from`, `to`; optional `username` and `password` |

**New channel** opens a form for those fields. **Edit** updates the same
row (the plaintext email password is never shown again; leave the field
blank to keep the stored password). **Delete** removes the channel.
Pipelines that still point at a deleted channel will fail until you
retarget them.

A disabled channel is rejected at delivery time. Pipeline notify steps
address a channel by name or id. Channel names are unique; creating or
renaming to a name already in use is rejected.

## Notices

Unread in-app notices show a **New** badge. Use **Mark as read** on one
notice or **Mark all as read** when any are unread. Opening the page
does not mark them read by itself; the read flag is stored and survives
a refresh.

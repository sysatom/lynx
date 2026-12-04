# Notifications

The Notifications page leads with delivery channels and in-app notices
produced by pipeline `notify` actions (including the implicit in-app
path when a step has no channel). Delivery rules are a secondary
settings group at the bottom of the page. The top navigation shows an
unread count on Notifications only (not Events or other items). The
badge is the number of unread in-app notices, hides when the count is
zero, and updates when you mark a notice (or all notices) as read.

## Delivery rules

**Delivery rules** sits below Channels and Notices and starts collapsed,
in a white card like the sections above. The closed row shows compact status chips with
on/off dots (for example `Quiet hours: Off` and `Storm suppression: On`).
Expanding it reveals the form in the same card. Quiet hours come first;
storm suppression is under a divider. Subordinate fields stay collapsed
while their switch is off. **Save** stays muted until you change something. Rules still apply when the section is
closed. Rules apply only to webhook, ntfy, and email. In-app notices
and channel **Test** are never held.

### Quiet hours

When enabled, external deliveries inside the daily window are stored
and flushed as a digest when the window ends. Set an IANA timezone
for the window (for example `Asia/Hong_Kong`), not the browser clock.
A window may cross midnight (`22:00`–`07:00`).

### Storm suppression

When enabled, Lynx allows at most **Max immediate** deliveries of the
same title on the same channel inside the window (default: 1 per 60
seconds). Further matches wait for a digest. This is separate from
the short per-channel send gap.

Held items survive a process restart in Postgres. A background pass
runs about once a minute to flush digests and prune storm markers.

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
blank to keep the stored password). **Test** is on each row in Actions, and also in the channel form.
Both send a fixed probe ("Lynx test") through the same delivery path
as a real notify. The list button tests the saved channel (including
the stored email password). The form button uses the values currently
in the form; the channel does not have to be saved first, and a blank
email password keeps the stored password when editing. A disabled
channel can still be tested. The list and the form show success, or
the delivery error. An in-app test writes a notice on this page.
**Delete** is in the row's more menu (···) and removes the channel.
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

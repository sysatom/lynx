# Notify channel management UI and delete API

## Why

Pipeline notify actions already deliver to inapp, webhook, ntfy, and email
channels, and `POST /api/v1/notify/channels` could create or upsert one, but
there was no way to list, edit, or delete channels from the panel, and no
delete API. Operators had to call the save endpoint by hand and could not
remove a channel.

## Decision

- Store: `GetNotifyChannel`, `DeleteNotifyChannel`, and `SaveNotifyChannel`
  updates by id when one is supplied. Name conflicts on create still upsert
  kind/config/enabled and keep the existing id (instead of
  `UpdateNewValues`, which would have rotated it).
- API: `GET /api/v1/notify/channels` lists channels with email passwords
  redacted; `POST /api/v1/notify/channels` now accepts optional `id` for
  edits, validates the four kinds and required config fields, and keeps an
  existing email password when the edit leaves the password blank;
  `DELETE /api/v1/notify/channels/:id` removes a channel.
- The Notifications page gains a Channels table (create / edit / delete)
  using the same dialog and confirm patterns as Pipelines and Auth. The
  four kinds share one form; kind-specific fields are shown in the dialog.
  Email passwords are never rendered back into the page.

## Gave up

A standalone channels page and a dedicated enable/disable endpoint. The
notifications screen is where deliveries already surface, and enabled is
edited in the same form as the rest of the channel.

## How we know

View tests render the empty and populated channel table plus the create
dialog for all four kinds. `parseNotifyChannelBody` unit tests cover
validation. `NotifyChannelSummary` / redaction tests confirm destinations
are shown and passwords are stripped.

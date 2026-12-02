# Events

Each ingested [RawEvent](../architecture/naming.md) is projected 1:1 into
an Event row for the panel. The Events page lists recent Events. Open a
row for its detail, including the payload.

Use the page filters to narrow by search text, type, source, severity, or
read status. Unread Events show a **New** badge. Event status can be
marked read through `POST /api/v1/events/:id/read`.

The panel's default time window is `panel.default_days` in `lynx.yaml`
(7 days in the template). Events older than `retention.event_days` (60
in the template) are eligible for deletion. RawEvents have no TTL yet.

Events arrive from [ingest](./ingest.md) (exporters or `POST /api/v1/ingest/events`)
and from [connectors](./connectors.md).

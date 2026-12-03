# Events

Each ingested [RawEvent](../architecture/naming.md) is projected 1:1 into
an Event row for the panel. The Events page lists recent Events. Open a
row for its detail, including the payload. The list, the detail page,
and Stats (By source and the details table) show a 16px monochrome SVG
icon next to each Source name. Icons are resolved at read time from the
source (`IconForSource` / `IconAssetPath`); they are not stored. Known
sources use a service mark under `/static/img/sources/`. An unknown or
empty source uses the generic `event` mark; the source name stays
visible beside the icon (an empty source shows the fallback label
`event`).

When the RawEvent payload already contains a specific upstream http(s)
address (the article, issue, pull request, task page, and similar), the
Source name on the list and detail pages is a link that opens that page
in a new tab. Sources without a usable URL stay plain text. Stats
aggregations are not linked: they are not a single event.

An empty Events list explains the next step: create an ingest token on
Auth and POST to `/api/v1/ingest/events`, or enable a connector in
`lynx.yaml`.

Use the page filters to narrow by search text, type, source, severity, or
read status. Unread Events show a **New** badge. Event status can be
marked read through `POST /api/v1/events/:id/read`.

The panel's default time window is `panel.default_days` in `lynx.yaml`
(7 days in the template). Events older than `retention.event_days` (60
in the template) are eligible for deletion. RawEvents have no TTL yet.

Events arrive from [ingest](./ingest.md) (exporters or `POST /api/v1/ingest/events`)
and from [connectors](./connectors.md).

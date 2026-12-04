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
in a new tab. Sources without a usable URL stay plain text. To narrow
the list to one source, use the Source dropdown, a dismissable Source
chip, or the small filter control next to the name — not the name
itself. Stats By type, By source, and the Type and Source cells in the
details table link to the Events list with that filter applied.

An empty Events list explains the next step: create an ingest token on
the Tokens page and POST to `/api/v1/ingest/events`, or enable a connector in
`lynx.yaml`.

Use the page filters to narrow by search text, type, source, severity, or
read status. The Type and Source dropdowns list the distinct values
seen in the current panel time window (`panel.default_days`), not just
the current page or the other active filters. A value that is present
in a shared URL but missing from that window still applies and stays
visible in the control. Filters combine with the existing search box
and are written to a shareable URL (`q`, `type`, `source`, `severity`,
`status`, and `page`). Keyword search is constrained to the same panel time window, so the inbox does not scan the full event history. Active filters also appear as chips beside the
form; dismissing a chip removes only that dimension. Clear removes every
filter and returns to page 1, but keeps the current view.

The View control sits at the top right of the Events header, aligned
with the title, and switches the list between a timeline (the default)
and grouping by source or type. Search, type, source, severity, status,
and filter chips stay in the compact filter card below. Grouping is
display-only: each row is still one Event, in the same newest-first
page as the timeline. Group headers show a count for the current
filters over the whole time window and can be collapsed. Collapse state
is stored in the `hide` query parameter (comma-separated keys) together
with `group=source` or `group=type`. Do not treat this as a merged or
deduplicated alert dashboard.

Unread Events show a small accent dot to the left of the title.
Event status can be marked read
through `POST /api/v1/events/:id/read`. Clicking a type on an event
row (or on the event detail page) opens the Events list filtered to
that type, keeping any other active filters.

Timestamps in the panel (the Events When column, event detail, Runs,
notifications, Health, Tokens, and Stats) are shown in the browser's
timezone. Values are stored in UTC. The Events When header shows the
displayed offset (for example `When (GMT+8)`); cells use `MM-DD HH:mm`,
with the full year and timezone on hover. On Stats, Events over time
uses hourly buckets for the 24-hour and 7-day ranges, and daily buckets
for 30 days (oldest to newest, left to right), with axis ticks and a hover
tooltip for the bucket range and count. The Details table
lists newest buckets first. The Bucket header shows the displayed offset
(for example `Bucket (GMT+8)`); cell values use `YYYY-MM-DD HH:mm`
without a repeated zone or seconds.

The panel's default time window is `panel.default_days` in `lynx.yaml`
(7 days in the template). Events older than `retention.event_days` (60
in the template) are eligible for deletion. RawEvents have no TTL yet.

The Stats page uses that default when `panel.default_days` is 1, 7, or
30 (otherwise 7 days). A 24 hours / 7 days / 30 days control changes
the charts and summary numbers for a real window and keeps the
selection in the `range=24h|7d|30d` query parameter.

Events arrive from [ingest](./ingest.md) (exporters or `POST /api/v1/ingest/events`)
and from [connectors](./connectors.md).

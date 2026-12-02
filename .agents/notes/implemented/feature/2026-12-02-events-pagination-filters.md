# Events search, filters, and numbered pagination

## Decision

`/app/events` replaces cursor "Load more" with numbered offset pagination
and adds search plus filters. The filter state lives in the query string
(`q`, `type`, `severity`, `status`, `page`), so filtered views are
shareable and work without HTMX; with HTMX, the filter form and pagination
links refresh only `#events-results` (the same handler returns the
`EventsResults` fragment when `HX-Request` is set) and push the URL.

- Search matches Event title or type, case-insensitively
  (`TitleContainsFold` / `TypeContainsFold`).
- Type options come from the distinct Event types inside the panel window
  (`ListEventTypes`), so exporter-defined types outside the catalog remain
  filterable. Severity and status are the closed domain enums; unknown
  values in a hand-edited URL are ignored instead of erroring.
- Page totals come from `CountEventsMatching`, which shares one predicate
  builder with `ListEvents` so the count and the page cannot drift apart.
  A requested page past the end clamps to the last page.
- The old `/app/events/rows` cursor endpoint and the events cursor helpers
  are removed; pipeline run history keeps its own cursor "Load more".

## Trade-offs

- Offset pagination can shift rows when new Events arrive between page
  views, unlike the cursor it replaces. Accepted: the panel is a
  single-user homelab view, and numbered pages plus a filtered total are
  worth more here than insert stability.
- Search is a substring `ILIKE`-style scan over the panel window, with no
  full-text index. Fine at homelab volume; revisit if the events table
  grows enough for the scan to matter.

## Success

`internal/views` tests render the filter form with preserved values and
selected options, assert numbered pagination links keep the filter query,
assert the filtered empty state, and assert no "Load more" control or
`/app/events/rows` reference remains on the events page.

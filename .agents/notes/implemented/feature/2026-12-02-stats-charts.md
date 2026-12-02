# Stats page: charts instead of a lone table

## Why

The Stats page rendered rollups only as a bucket/type/source/severity
table. With hourly buckets over the 7-day panel window that is up to a
few hundred rows with no visible shape: spikes, dominant types, and
severity mix could not be seen at a glance.

## Decision

- `StatsPage` now leads with KPI cards (total events, distinct types,
  distinct sources, peak bucket), a per-bucket timeline bar chart, and
  horizontal breakdown charts by type, source, and severity (top 8 each,
  busiest first). The original details table stays below the charts,
  paginated at 20 rows per page via `?page=` with the numbered
  pagination control the Events page uses, so no exact value is lost.
  Pagination is a view-layer slice (`DetailsRows`): charts always
  aggregate the full window, only the table is paged, and links carry
  a `#stats-details` fragment so flipping pages stays at the table.
  Out-of-range pages clamp to the last page.
- Aggregation lives in `internal/views/models.go` on `StatsPageData`
  (`Total`, `Timeline`, `Peak`, `ByType`, `BySource`, `BySeverity`):
  pure functions of the rollup rows the handler already loads. No new
  store query, API change, or handler change. `Timeline` zero-fills
  hours between the first and last bucket (rollup buckets are
  hour-truncated), so empty hours show as gaps instead of compressing
  the time axis; the fill is capped at 32 days of hours.
- Charts are server-rendered CSS bars (flex columns and track/fill
  rows) with inline height/width percentages. This keeps the design
  system's local-only rule from `2026-12-02-web-ui-design-system.md`:
  no CDN, no JavaScript chart library, works offline on the LAN, and
  follows the light/dark CSS variables. Timeline bars carry `title`
  tooltips; the chart container is a `role="img"` with an aria summary,
  and the details table remains the accessible exact-values path.

## Gave up

- Interactive chart features (hover crosshairs, zoom, live refresh,
  stacked severity per bucket). They would need a JS chart dependency
  or a hand-rolled SVG/JS layer; the static shape plus the table covers
  the homelab triage need. A stacked timeline can be added later by
  splitting each `StatPoint` by severity without changing the data path.

## How we know

- `internal/views/pages_test.go` covers the aggregation (totals,
  per-bucket summing, earliest-bucket peak tie-break, busiest-first
  slices with total-share percentages, minimum bar height), the
  details pagination (page slicing, clamping, showing range, link
  collapsing), and asserts the rendered page contains the KPI cards,
  timeline and breakdown charts with expected bar styles, and the
  retained details table.
- The empty state still renders without any chart markup.
- `go tool task lint` and `go tool task test` pass.

# About page, trigger severity, and browser-local times

## Why

The panel had no About page. Pipeline triggers could only match on
RawEvent type, so a definition could not be narrowed by severity.
User-visible timestamps were rendered as fixed UTC strings.

## Decision

- `/app/about` is an authenticated About page. The footer (and the
  last primary-nav item) link to it. Copy is factual: Lynx is an
  event hub for homelab and LAN use, RawEvent 1:1 Event, the closed
  pipeline step set, the default listen address, and links to the
  source repository and `docs/user-guide`. No product version or
  license is shown; none is declared in the repository.
- `pipeline.Trigger` gains optional `severity`. Empty severity (and
  existing definitions without the field) still match every severity.
  Empty type still matches every type. When both are set, both must
  match (AND). Severity is the Event severity from the type catalog
  (`catalog.Lookup(type)`), the same value written on the Event row.
  Unknown severity values are rejected on save. `RunDefinition`
  still ignores the trigger.
- Visible times keep a UTC fallback inside `<time datetime="…">`
  (`data-local="occurred"` or `datetime`). `app.js` rewrites them
  with `Intl.DateTimeFormat` in the browser's timezone, including
  after HTMX swaps. `html.js` hides unformatted `<time data-local>`
  nodes so the UTC fallback does not flash. Storage and cursor
  query parameters stay UTC.

## How we know

`go test ./pkg/pipeline ./internal/views ./internal/server` and
`go tool task lint`.

# Empty states with a next step, and Source upstream links

## Why

Empty lists often said only that nothing was here yet. Operators still
had to guess the next action. Source was displayed with its icon, but
clicking it did not open the upstream object even when the RawEvent
payload already had a URL.

## Decision

- Empty states that were only observational now name a real next step
  (Auth ingest tokens, `lynx.yaml` connectors, a pipeline notify step,
  enabling a pipeline, or that Health has nothing to fix). Pages that
  already explained how to create a pipeline, channel, token, or how to
  clear filters were left as they were. Stats by-dimension "No data."
  is now "No events in this breakdown."
- Source on the Events list and Event detail becomes a new-tab link
  when `UpstreamURL` can be resolved from the stored RawEvent payload.
  The resolver (`event.UpstreamURL`) reads existing keys such as
  `html_url`, `url`, `link`, `generatorURL`, and nested GitHub/Karakeep
  fields. It accepts only http(s) pages, skips API URLs (`/api/`,
  `api.github.com`), `file:` / `javascript:` / relative values, and
  does not invent a service homepage. No new Event/RawEvent column is
  stored. Stats Source labels stay unlinked because they are aggregates.
- The icon markup from the previous source-icon work is unchanged
  (`SourceLabel`, `IconAssetPath`, `/static/img/sources/`). `{{ .icon }}`
  is unchanged.

## How we know

`go test ./pkg/event ./internal/views ./internal/server` and
`go tool task lint`.

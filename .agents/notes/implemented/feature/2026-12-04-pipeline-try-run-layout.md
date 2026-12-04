# Pipeline Try a run panel layout

## Why

All seven Try fields shared one auto-fit grid. The six-row Payload
textarea sat in the same row as single-line selects and inputs, so the
row stretched to the textarea height and left large blank areas under
the other fields. Type, Source, and Title each repeated the
"(pasted payload)" suffix, and the run scope controls were mixed in
with the sample-event fields, so the order — pick a sample, then pick
how far to run — was not visible.

## Decision

- Split the panel into two headed groups, "Sample event" and
  "Run options", with the second group separated by a top border.
  Group headings reuse the editor's small uppercase section style.
- Sample event: Existing RawEvent and Payload JSON share a two-column
  row (textarea shortened to five rows). Type / Source / Title form a
  three-column row under one subhead, "Pasted payload details —
  ignored when a RawEvent is selected"; the repeated label suffix is
  dropped.
- Run options: Run mode and Step share a two-column row (mode wider,
  its option text is longer). Live delivery keeps its full warning
  text, and Try run is now a primary button like Save.
- Result steps are separated by hairlines, and the detail key column
  narrows from 7rem to 6rem.
- All control ids, the `lynxTryPipeline` handler, and request fields
  are unchanged, so `public/js/pipelines.js` needs no change. Below
  760px every group collapses to one column.

## How we know

`go tool task lint`, `go test ./internal/views/ -run TestPipeline`,
and a rendered preview of the editor page in a browser at desktop
and 390px widths (sample/result mirroring a real dry run).

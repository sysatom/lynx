# Nav About removal, real pipeline back links, and a Tokens back link

## Why

The primary navigation carried an About item the operator no longer
wants there. The pipeline editor, run history, and dead-letters pages
all labelled their back link "Back to pipelines" and always went to
`/app/pipelines`, even when the reader had arrived from run history,
the editor, or Health. The Tokens page is entered from Apps
("Manage tokens") but offered no way back to it besides the nav.

## Decision

- Remove About from the primary navigation only. The `/app/about`
  route, page, and footer link stay, so About remains reachable; the
  About page no longer claims an active nav item.
- The three pipeline back links keep `href="/app/pipelines"` as the
  fallback and call the new `lynxGoBack(event)` in `app.js`. A
  modified or non-left click keeps the browser default. Otherwise,
  when this tab has history and the referrer is a same-origin page
  other than the current one, the link goes to that real previous
  page via `history.back()`; direct opens, new tabs, and external
  referrers fall back to `/app/pipelines`. A bare unconditional
  `history.back()` was rejected: it can leave the panel on a
  direct-open or external entry.
- Tokens gets a "Back to Apps" link to `/app/apps`, its entry point,
  above the page header. It is a plain link, not a history back:
  Apps is always its parent.

## How we know

`go test ./internal/views` (layout asserts no nav About but keeps the
footer link; the About, pipeline editor/runs/DLQ, and Tokens page
tests assert the new links and the `lynxGoBack` handler with its
`/app/pipelines` fallback href), `go tool task lint`, and a Node
stub smoke of `lynxGoBack` for the same-origin previous-page,
external-referrer, and no-referrer cases.

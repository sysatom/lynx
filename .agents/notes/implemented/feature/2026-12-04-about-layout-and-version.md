# About page layout, and a real build version

## Why

The About card had no `.card-body`, so copy sat flush against the
card border, and the repository links were a plain bullet list mixed
in with prose. The page also showed no version: an operator could
not tell which build was running. The earlier About note said no
version is shown because none is declared in the repository; that
decision is superseded here by declaring one properly instead of
hardcoding a string on the page.

## Decision

- Build identity lives in the root `version` package (`Buildtags` /
  `Buildstamp`), aligned with flowbot. About shows `Buildtags`. See
  `../process/2026-12-04-version-align-flowbot.md` for the current
  stamp path (this note originally introduced a `pkg/version` helper
  that that process note replaced).
- About layout: copy now sits in `.card-body`; Version, Listen
  address, Source repository, and Operator guides form a definition
  list with hairline-separated rows (muted label column, mono chips
  for values). Pipeline steps are quiet `code-chip` tags, not prose.
  The port-forward warning sits below the card as a standalone
  `alert-warning` bar with the same triangle icon as the Health TLS
  hint. The card uses the shared `.container` width (no 40rem cap).
- `AboutPage` takes the version as a parameter; the handler passes
  `version.Buildtags`. The page test asserts the passed version is
  rendered.

## How we know

`go test ./version ./internal/views ./internal/server`,
`go tool task lint`, plus a rendered light-theme preview of the page
in a browser.

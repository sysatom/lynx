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

- New `pkg/version` package. `Version` is a link-time variable set
  with `-ldflags "-X github.com/sysatom/lynx/pkg/version.Version=..."`.
  `String()` returns the injected release version when set; otherwise
  it falls back to `dev+<short vcs.revision>` (`-dirty` when the
  working tree was modified) from `runtime/debug.ReadBuildInfo`, and
  plain `dev` when no VCS stamp exists. Nothing is hardcoded in the
  templates.
- `deployments/Dockerfile` passes its existing `VERSION` build arg
  (the git tag, from the Docker workflow) into the builder-stage
  `go build`, so published images report their tag on the About page;
  local builds report the commit they were built from.
- About layout: copy now sits in `.card-body`; Version, Listen
  address, Source repository, and Operator guides form a definition
  list with hairline-separated rows (muted label column, mono chips
  for values). Pipeline steps are quiet `code-chip` tags, not prose.
  The port-forward warning sits below the card as a standalone
  `alert-warning` bar with the same triangle icon as the Health TLS
  hint. The card uses the shared `.container` width (no 40rem cap).
- `AboutPage` takes the version as a parameter; the handler passes
  `version.String()`. The page test now asserts the passed version is
  rendered instead of asserting that no version appears, because
  showing the real build version is the intended behavior.

## How we know

`go test ./pkg/version ./internal/views ./internal/server`,
`go tool task lint`, `go version -m` on a plain build (shows
`vcs.revision`, so the page renders `dev+<revision>`) and on an
`-ldflags -X ...Version=v0.2.0` build (shows the injected release),
plus a rendered light-theme preview of the page in a browser.

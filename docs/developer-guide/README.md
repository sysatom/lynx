# Developer guide

Break-glass procedures and exporter work that day-to-day panel operation
does not need. Operator-facing ingest, pipelines, and notifications live
in the [user guide](../user-guide/README.md).

- [Exporters](./exporters.md) — writing and running ingest exporter CLIs
- [Break-glass auth reset](./break-glass.md) — recover when TOTP and recovery codes are lost
- [Reverse proxy for GitHub OAuth](./reverse-proxy.md) — expose only the GitHub callback and webhook paths

## Quality gate

`go tool task check` is the quality gate, locally and in CI. It:

1. Asserts generated code is in sync: `templ generate -check` (the
   templ CLI from the go.mod pin, via `go run`) and Ent generate
   followed by `git diff --exit-code -- internal/store/ent/gen`. Other
   dirty files are ignored.
2. Cross-`go vet`s exporter CLIs for linux/amd64, linux/arm64,
   darwin/amd64, darwin/arm64, and windows/amd64 (`vet:exporters`).
3. Runs `go tool task lint` (Go, testify, actionlint, and oxlint).
   Lint is fail-closed.
4. Runs `go tool task test:race` (needs CGO and a C compiler). Local
   runs default to `-count=1`; CI uses `COUNT=10`.
5. Runs `go tool task test:specs` (needs Docker / testcontainers).

The Build workflow (`.github/workflows/build.yml`) runs this gate as
the `check` job on `ubuntu-latest` (gcc and Docker are available
there), plus separate `build` (`task build:all`) and `secure` (gosec,
govulncheck) jobs. Docker image publish and exporter packaging stay
in their own tag-triggered workflows and are not part of `check`.

Use `check` locally before a release or a large refactor. If Ent
generation fails on Go 1.27, use Go 1.26 for the `ent` /
`check:generate` step as noted on the `ent` task.

Version stamps use the root package `github.com/sysatom/lynx/version`
(`Buildtags`, `Buildstamp`), including the server Dockerfile and
exporter GoReleaser ldflags. There is no `pkg/version`.


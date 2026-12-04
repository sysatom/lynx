# Developer guide

Break-glass procedures and exporter work that day-to-day panel operation
does not need. Operator-facing ingest, pipelines, and notifications live
in the [user guide](../user-guide/README.md).

- [Exporters](./exporters.md) — writing and running ingest exporter CLIs
- [Break-glass auth reset](./break-glass.md) — recover when TOTP and recovery codes are lost
- [Reverse proxy for GitHub OAuth](./reverse-proxy.md) — expose only the GitHub callback and webhook paths

## Quality gate

`go tool task check` is the local quality gate. It:

1. Regenerates templ and Ent code, then `git diff --exit-code` on only
   `internal/views/*_templ.go` and `internal/store/ent/gen` (other dirty
   files are ignored).
2. Cross-`go vet`s exporter CLIs for linux/amd64, linux/arm64,
   darwin/amd64, darwin/arm64, and windows/amd64 (`vet:exporters`).
3. Runs `go tool task lint` (Go, testify, actionlint, and oxlint).
4. Runs `go tool task test:race` (needs CGO and a C compiler).
5. Runs `go tool task test:specs` (needs Docker).

CI (`build.yml`) already runs lint, tests, race, specs, and build as
separate jobs and is unchanged. Use `check` locally before a release or
a large refactor. If Ent generation fails on Go 1.27, use Go 1.26 for
the `ent` / `check:generate` step as noted on the `ent` task.

Version stamps use the root package `github.com/sysatom/lynx/version`
(`Buildtags`, `Buildstamp`), including the server Dockerfile and
exporter GoReleaser ldflags. There is no `pkg/version`.


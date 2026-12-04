# flog leaf, same-package splits, and quality gate

## Why

Exporter binaries and `pkg/exporter` pulled in the large `pkg/config`
graph only because `pkg/flog` imported it for Fx wiring. `models.go` and
`pages_test.go` in `internal/views`, and `pkg/config/config.go`, were
size outliers. Local quality gates for generate-sync, exporter cross-vet,
and a single `task check` were missing or incomplete.

## Decision

- P0: `pkg/flog` is a leaf. `flog.Options` (alias `flog.Config`) stays
  in flog. `FromConfig` / `FxModule` moved to `internal/server` as
  `FlogOptions` and `FlogModule`. `cmd/lynx` uses `server.FlogModule`.
  Logging behavior is unchanged.
- P1: same-package splits of `internal/views` models and page tests by
  page domain, and of `pkg/config` into `config.go`, `connectors.go`,
  `defaults.go`, and `validate.go`. Exported APIs unchanged.
- Gates: `.gitignore` now also ignores `.agents/`; `.dockerignore`
  ignores `dist`. `vet:exporters` cross-vets the four exporter CLIs.
  `go tool task check` runs templ `-check`, Ent generate +
  `git diff --exit-code` on `internal/store/ent/gen`, `vet:exporters`,
  lint, race, and Docker specs. CI `build.yml` is unchanged.
  Version stamps already use `github.com/sysatom/lynx/version`.
- P2 webhook: shared Gitea/Grafana/Uptime Kuma type strings live in
  `pkg/event/source_types.go`. Connectors re-export the same names.
  `pkg/webhook` no longer imports those connector packages.
- P2 config direction flip and P3 connector metatest / fake-file split
  are left as follow-ups. Config flip + outbox shutdown log noise:
  [proposed](../../proposed/architecture/2026-12-04-connector-config-and-outbox-shutdown-log.md).

## How we know

- `go list` shows `pkg/flog` does not import `pkg/config`. Exporter
  binaries no longer depend on `pkg/config` through flog.
- Package tests for flog, server, views, config, webhook, event, and
  the three uncoupled connectors passed. `go tool task vet:exporters`
  and `go tool task check:generate` passed. Further lint / race / specs
  results are in the workstream report.
- Nothing was committed or pushed.

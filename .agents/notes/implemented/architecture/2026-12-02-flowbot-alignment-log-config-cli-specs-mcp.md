# Align logging, config/CLI, BDD specs, and MCP with flowbot

## Why

A stack audit against flowbot found the core libraries already aligned
(Fiber, Ent, Watermill, sonic, fx, testify at identical versions) but four
surfaces deliberately or accidentally divergent: Lynx logged with the
standard `log` package while flowbot uses zerolog via `pkg/flog`; config
was read with `goccy/go-yaml` and a stdlib `flag` entrypoint while flowbot
uses Viper+pflag and cobra; the BDD specs used stdlib `testing` plus a
`docker run` harness (the 2026-12-02 BDD note explicitly gave up
Ginkgo/testcontainers to avoid new dependencies); and `/mcp` was a
hand-rolled JSON-RPC-ish surface while flowbot serves the official
`modelcontextprotocol/go-sdk`. The owner asked for these four to align.

## Decision

- **Logging**: new `pkg/flog` mirroring flowbot's package shape
  (`flog.go`, `fx.go`, `fx_logger.go`, `watermill.go`): zerolog with
  console or JSON output, per-module levels, burst sampling, lumberjack
  file rotation under the XDG config dir, an in-memory ring of recent
  errors (`RecentErrors`, for health display), an `fx` module that
  initializes from `config.Log`, an fx-event logger, and a Watermill
  adapter that discards Info chatter. All own-code `log.Printf` call sites
  (`internal/server`, `cmd/lynx`, `cmd/exporter/docker`) now go through
  flog; the outbox publisher/subscriber use `flog.WatermillLogger`
  instead of `watermill.NopLogger`. A new `log:` section in
  `lynx.yaml` / `docs/reference/config.yaml` feeds it.
- **Config/CLI**: `pkg/config.Load` is Viper-based (local `viper.New`,
  `${VAR}` env expansion of the file re-read like flowbot's
  `expandConfigFileEnv`, unmarshal over the `Default()`-populated struct
  so absent keys keep defaults), with `mapstructure` tags added
  alongside `json`/`yaml`. Missing file still returns defaults (Lynx's
  documented behavior; flowbot errors instead). A review follow-up
  removed the initial `BindPFlags(pflag.CommandLine)` call: cobra owns
  Lynx's flags, so the binding had no flags to bind.
  `goccy/go-yaml` is no longer imported. `cmd/lynx` is a cobra root
  command (`--config` persistent flag, `reset-auth` subcommand replacing
  the `os.Args` check); the fx graph wires `flog.FxModule` and
  `fx.WithLogger(flog.NewFxLogger)`.
- **Specs**: `tests/specs` is a Ginkgo/Gomega suite
  (`specs_suite_test.go`, `RunSpecs`) behind the `integration` build tag,
  so plain `go test ./...` no longer compiles it. `BeforeSuite` boots the
  stack: testcontainers PostgreSQL (`modules/postgres`, log wait
  strategy) and a generic Redis container, or `LYNX_BDD_BASE_URL`
  external mode as before. Helpers and the five specs were ported from
  `*testing.T`+`require` to Gomega (`Expect`, `Eventually` with
  timeout/polling); `LYNX_BDD=1` gating and the `docker run` harness are
  gone. `task test:specs` / `test:specs:ci` mirror flowbot's entrypoints
  (ginkgo CLI via the `tool` block); the CI `bdd` job runs
  `go tool task test:specs:ci`.
- **MCP**: `internal/server/mcp.go` now registers `list_events`,
  `list_pipelines`, and `trigger_pipeline` on the official SDK server and
  serves it with the stateless Streamable HTTP handler (`JSONResponse`)
  through Fiber's `adaptor`, still behind
  `requireIngestTokenOrSession`. Tool payloads are returned as both text
  and structured content; unknown RawEvent ids and bad arguments are
  tool errors (`IsError`) instead of HTTP 400/404, and authenticated
  `GET /mcp` is 405. The BDD MCP spec speaks real MCP
  (`initialize`, `tools/list`, `tools/call`).
- **Dependencies** were added at flowbot's exact versions from the local
  module cache (zerolog v1.35.1, viper v1.21.0, cobra v1.10.2,
  pflag v1.1.0, go-sdk v1.8.0, ginkgo v2.34.0, gomega v1.44.0,
  testcontainers v0.45.0 + modules/postgres v0.44.0). A few transitive
  pins match flowbot's build list because the cache lacks the
  minimal-version zips (`locafero` v0.12.0, `mapstructure/v2` v2.5.0,
  `go-toml/v2` v2.4.3, `gopsutil/v4` v4.26.10, `segmentio/asm` v1.2.0);
  `go mod tidy` still cannot run fully offline because
  testcontainers' dependency-test packages (`moby/sys/mount`) have no
  zips in the cache, so `go.mod` was maintained with `go get`/`go build`
  at `-mod=mod` and verified with `-mod=readonly` builds.

- Review follow-ups (same day, two-axis code review): `RecentErrors` is
  rendered by the Health page (`HealthPageData.RecentErrors`, mapped in
  `handleHealthPage`); module loggers are real call sites, not just
  configuration — `server` in `app.go`, `outbox` in `outbox.go` and the
  Watermill adapter, and `Sampled()` backs the per-tick outbox drain
  error so `log.module_level` and `log.sampling` take effect. The
  speculative surface was cut instead of kept for symmetry with
  flowbot: `Panic` (AGENTS.md bans non-init panic), `SetLevel`,
  `SetModuleLevel`, `ClearErrorBuffer`, and the `Error` alias of `Err`
  are gone. The master-key warning moved from `loadConfig` (stdlib
  `log`, before flog exists) into `serve`, where the fx-provided logger
  is guaranteed initialized. Exporters document `LYNX_LOG_LEVEL` in
  `cmd/exporter/README.md` as their env-based log knob, shared by
  `lynx reset-auth`.

## Gave up

- flowbot's `flog` extras that have no Lynx consumer: Slack alarm hook,
  OpenTelemetry trace correlation (`Ctx`), and the full fx-event
  verbosity matrix. `RecentErrors` was kept because Lynx's health page
  is the analogous surface.
- flowbot's config file watching, validation, and reachability checks:
  Lynx keeps its load-once semantics and existing clamping
  (`normalize`), only the loader library changed.
- A separate cobra CLI binary like flowbot's `cmd/cli`: Lynx has no
  HTTP client surface for one; cobra aligns the server entrypoint only.
- flowbot's `SynchronizedBeforeSuite` parallel specs: Lynx's
  single-owner setup (one-shot verification/recovery material) still
  requires one shared serial stack.
- flowbot's MCP catalog/scopes/audit/rate-limit/idempotency layer:
  Lynx keeps its three tools and ingest-token-or-session auth; only the
  protocol implementation moved to the SDK.

## How we know

- `go tool task lint` passes (revive, testifylint, actionlint over the
  updated workflow).
- `go tool task test` passes: 38 unit tests, including new
  `pkg/config` behavior tests (missing file returns defaults, partial
  file keeps defaults, `${VAR}` expansion, panel-day clamping) and
  `pkg/flog` tests (levels, module levels, recent-errors ring,
  config mapping).
- `go tool task test:specs` passes 5/5 Ginkgo specs against ephemeral
  testcontainers PostgreSQL/Redis, including the MCP spec performing a
  real SDK `initialize`/`tools/list`/`tools/call` round trip and a
  `trigger_pipeline` re-run. The spec caught two real protocol facts
  during the port: Fiber auth errors and SDK plain-text protocol errors
  are not JSON-RPC envelopes, so the spec's parser tolerates both.
- Templates, generated Ent code, and the pipelines UI are untouched;
  `go build ./...` under `-mod=readonly` with the local module cache
  (`GOMODCACHE` on the user cache, `GOPROXY=file://.../cache/download`)
  passes.

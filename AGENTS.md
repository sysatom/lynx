# Lynx

Event hub for homelab and LAN. Stack: Go 1.27.4+, PostgreSQL, Redis.

Module: `github.com/sysatom/lynx`.

## Pre-release stance

Until 1.0, prefer the correct foundation over compatibility shims. Domain names stay stable (`RawEvent`, `Event`). Do not introduce synonyms (`DataEvent`, inbox-as-event).

## Coding guidelines

* Prioritize correctness and clarity. Speed is secondary unless specified.
* Prefer existing files unless a new logical component is required.
* Exported symbols must have godoc. Unexported: comment only for non-obvious why.
* Do not write organizational comments that restate the code.
* Do not use emojis.
* Text in English: comments, docs, commit messages, code.
* NEVER git commit unless asked.
* Style covered by lint: follow `go tool task lint` / `revive.toml` / oxlint — do not restate here.
* Naming: [docs/architecture/naming.md](docs/architecture/naming.md).

## Web UI

Panel UI must stay restrained, hierarchical, and built for real operator
habits — not a marketing or “AI app” look.

* Restrained: reuse `public/css/app.css` tokens and components. No new
  visual system, decorative gradients, glow, heavy shadows, oversized
  radii, equal-weight dashboard grids, or ornamental icons.
* Hierarchy: the common task is obvious first (primary controls);
  rare or advanced fields are secondary (smaller block, divider, or
  quieter copy). Do not give every field the same visual weight.
* Real usage: short operational English labels and hints. An admin
  should finish the frequent path in a few clear controls, not fill a
  lab-style form of peer widgets.
* Product UI strings stay English. Match density and patterns already
  used on Events, Pipelines, Auth, and Notifications.

## Decisions and docs

* Non-trivial changes include an Agent Note in the same change. [scope](.agents/notes/README.md)
* One home per fact: [docs/AGENTS.md](docs/AGENTS.md)

## Verification

* Before editing a package, read the nearest nested `AGENTS.md`.
* After modifying code, run `go tool task lint`, then relevant tests (`go tool task test` or package-scoped `go test`).

## Testing policy

* Tests describe behavior, not correctness. When intended behavior changes, change the tests in the same PR and explain why. [policy](docs/testing/README.md)

## Boundaries

* pkg must not import internal. Gate: `go test ./internal/server -run TestPkgMustNotImportInternal`.
* Never write database query code outside `internal/store`.
* Never edit generated Ent code under `internal/store/ent/gen`.
* Persist RawEvent to PostgreSQL; Redis is for outbox delivery and the pipeline DLQ, not the event store.
* Cross-source side effects go through Pipeline actions, not ad-hoc handlers.
* Never use `encoding/json` Marshal/Unmarshal — use `github.com/bytedance/sonic` (`json.RawMessage` from stdlib is allowed).
* Never use `panic` outside initialization; never ignore errors.
* Use `http.NoBody` instead of `nil` in `http.NewRequest`.
* Never create directories with mode greater than 0750 unless documented.
* `http_request` action denies private/metadata IPs unless explicitly allowlisted in `lynx.yaml`.

## Commands

```bash
go tool task build
go tool task lint
go tool task test
go tool task format
go tool task ent
```

## Configuration

* Runtime: `lynx.yaml` (see `docs/reference/config.yaml`)
* Build: `taskfile.yaml`
* Lint: `revive.toml`
* CI: `.github/workflows/build.yml`
* Image publish: `.github/workflows/docker.yml`

## See also

* Agent Notes: [.agents/notes/README.md](.agents/notes/README.md)
* Naming: [docs/architecture/naming.md](docs/architecture/naming.md)
* Testing: [docs/testing/README.md](docs/testing/README.md)

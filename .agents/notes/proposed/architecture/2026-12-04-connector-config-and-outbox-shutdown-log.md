# Defer connector→config flip and outbox shutdown log noise

## Why

After the flog leaf / exporter decoupling work, two leftovers remain
visible but are not release blockers:

1. All 22 `pkg/connector/<name>` packages still import
   `github.com/sysatom/lynx/pkg/config` (config structs and wiring
   live in `pkg/config`; connectors take those types).
2. Spec AfterSuite cleanup can emit one Watermill Redis outbox line:
   `error read fail error="context canceled" … module=outbox
   provider=redis topic=lynx.raw_events`. That string is not owned by
   Lynx source; it is subscriber shutdown when the context is canceled
   (or the Redis container stops) while a read is in flight.

## Decision (defer)

- Do **not** flip config ownership into the 22 connector packages
  before release. Exporters already avoid `pkg/config`;
  `TestPkgMustNotImportInternal` guards `pkg`/`internal`; full race
  suite is green. Moving structs and rewriting connector constructors
  for import purity has negligible gain for stability, performance, or
  binary size relative to the churn.
- Treat the AfterSuite `context canceled` outbox line as expected
  shutdown noise when worker cancel and Redis teardown race. Confirm
  production SIGTERM still cancels/waits outbox workers before closing
  Redis. If the line is still noisy later, downgrade or ignore
  `context.Canceled` at the logging boundary — not urgent.

## Gave up

Import-graph purity for in-process connectors, and silence of that one
shutdown log, until a dedicated follow-up is worth the touch surface.

## How we know (when picked up)

- Config flip: `go list` shows no
  `pkg/connector/... -> pkg/config`; lint and package tests for
  connectors, config, and server still pass.
- Log: AfterSuite / SIGTERM shutdown no longer emits that line at
  error level (or only under debug), without masking real Redis read
  failures.

## Related

- Implemented: [flog leaf splits and check](../../implemented/architecture/2026-12-04-flog-leaf-splits-and-check.md)
  (P2 config direction flip called out as follow-up).

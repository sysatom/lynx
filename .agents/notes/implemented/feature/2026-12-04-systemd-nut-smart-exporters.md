# systemd and UPS/SMART exporters

## Why

Homelab hosts already send app events into Lynx, but unit failures, a
UPS going on battery, and SMART pre-fail or over-temperature still
lived only in `journalctl` / NUT / smartmontools. Operators wanted
those signals on the Events timeline with the same ingest contract as
the Docker exporter.

## Decision

- Follow the existing exporter pattern: one CLI per
  `cmd/exporter/<name>`, binary `lynx-exporter-<name>`, environment
  variables only, `pkg/exporter.Client`, 30s process heartbeats, fx
  lifecycle, `flog`.
- Two requested exporters: (1) systemd unit status as
  `lynx-exporter-systemd`; (2) UPS/SMART disk health as two CLIs,
  `lynx-exporter-nut` and `lynx-exporter-smart`, so either can run
  alone. Shared poll loop, env helpers, and bounded command exec live
  in `pkg/exporter`.
- No default watch-everything lists. Units, UPS names, and devices are
  required env lists. First poll is a silent baseline. systemd ignores
  activating/deactivating/reloading until a stable state.
- Sources: `systemd`, `nut`, `smart` (hostname is a payload field, not
  a source suffix, matching `docker`). Types are registered in
  `DefaultCatalogEntries`. Apps cards get display names and custom
  monochrome source icons.
- Ingest uses `Idempotency-Key` equal to the stable `external_id`. The
  shared client now uses `pkg/httpx` and retries HTTP 503 with
  `Retry-After`.
- Linux host tools: `systemctl show`, `upsc`, `smartctl --json=c`.
  Tests inject command output so they pass on Windows. `LYNX_SMART_SUDO=1`
  runs `sudo -n smartctl`; a sudoers example is documented. Secrets
  are not logged.

## How we know

Package tests cover env parsing, client idempotency and 503 retry,
systemd/NUT/SMART parse and baseline-then-transition ingest. Lint and
`go test -count=1` on touched packages, plus `test:specs` when Docker
is available, are recorded on the work branch.

## Leftover risk

These agents need `systemctl` / `upsc` / `smartctl` on the watched
Linux host; a Windows checkout can only compile and run fixture tests.
Command poll errors fail that poll (and are retried next interval)
rather than emitting a Lynx event. NUT on-battery reminders reuse
`nut.ups.on_battery` and can retrigger pipelines; disable with
`LYNX_NUT_REMINDER=0`.
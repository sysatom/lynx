# Exporters

Exporters are standalone CLIs under `cmd/exporter/<name>`. They turn
external records into Lynx [RawEvents](../architecture/naming.md) by
calling `POST /api/v1/ingest/events`. They never write the database.

Operator steps for issuing ingest tokens and calling the ingest API are
in the [user guide](../user-guide/ingest.md). Binary naming is
`lynx-exporter-<name>`, as in [architecture naming](../architecture/naming.md).

## Contract

Use `pkg/exporter.Client` with a Lynx base URL and an ingest API token.
Exporters have no config file; they read environment variables:

| Variable | Role |
|----------|------|
| `LYNX_URL` | Server base URL; default `http://127.0.0.1:6123` |
| `LYNX_TOKEN` | Ingest API token; required |
| `LYNX_LOG_LEVEL` | Log level for `pkg/flog` (default `info`) |

`Client.Ingest` POSTs `{"events":[...]}` to `/api/v1/ingest/events` with
`Authorization: Bearer <token>`. `Client.IngestKeyed` adds an
`Idempotency-Key` header (max 256 characters). A 503 response is retried
up to twice, honoring `Retry-After` (capped at 30s). The client uses the
shared `pkg/httpx` transport (30s timeout, 2 MiB body cap). Map each
external record to `event.IngestItem` with a stable
`(source, external_id)` so retries do not create duplicate facts.
Prefer catalog-friendly types in `<source>.<entity>.<event>` form, and
set `title` when the source has one.

`Client.Heartbeat` POSTs `{"source":"<name>"}` to
`/api/v1/ingest/heartbeat` on a fixed cadence (bundled exporters:
immediately, then every 30s). The Apps page treats an exporter as
Connected only while `last_alive_at` is within 90s; event ingest alone
updates `last_seen_at` and does not keep the process Connected.
Shared polling exporters also honor `LYNX_HOSTNAME` (payload hostname)
and `LYNX_CMD_TIMEOUT` (default 10s, 15s for SMART).

## Add a new exporter

```text
cmd/exporter/<name>/main.go
```

Build the binary as `lynx-exporter-<name>`. The Docker events exporter
under `cmd/exporter/docker` is the reference implementation.

## Bundled exporters

The tree ships four CLIs. `lynx-exporter-docker` follows the Docker
Engine events stream. The other two requested exporters are:

1. **systemd unit status** — `lynx-exporter-systemd`
2. **UPS / SMART disk health** — two CLIs so you can enable one without
   the other: `lynx-exporter-nut` (Network UPS Tools / `upsc`) and
   `lynx-exporter-smart` (`smartctl`)

They are meant to run **on the Linux host being watched**, even though
the binaries also compile on Windows (command polling is tested with
fixtures; `systemctl` / `upsc` / `smartctl` are typically absent on a
Windows checkout).

Build them from the repository root:

```bash
go tool task build:exporter:docker
go tool task build:exporter:systemd
go tool task build:exporter:nut
go tool task build:exporter:smart
# or: go tool task build:all
```

On Windows the binaries land as `bin/lynx-exporter-*.exe`. Copy the
Linux-built binaries onto the host that has the corresponding tools.

Those `build:exporter:*` targets compile the current GOOS/GOARCH only
and do not stamp `version.Buildtags` / `version.Buildstamp`. Use the
release snapshot below for multi-platform, version-stamped binaries.

## Release packaging

Exporter archives are produced with GoReleaser from
`.goreleaser-exporters.yaml`. This is separate from the Lynx server
image published by `.github/workflows/docker.yml`. The repository is
private and pre-1.0; there is no first `v*` tag yet, and the commands
below do not create a tag or a GitHub Release.

### Local snapshot (dry-run)

From the repository root (no Docker required):

```bash
go tool task dist:exporters
# alias: go tool task release:exporters
```

The Task target runs `goreleaser release --snapshot --clean --config .goreleaser-exporters.yaml`
and writes artifacts to `dist/` (gitignored). Pin GoReleaser to v2.14.1
and install it once onto `PATH` (for example
`GOPROXY=https://proxy.golang.org,direct go install github.com/goreleaser/goreleaser/v2@v2.14.1`
if your global `GOPROXY` is `off`). This does not add GoReleaser to
`go.mod`. CI downloads the same version through goreleaser-action.

### Artifact layout

Each exporter is an archive named with title-case OS and `x86_64`
for amd64 (`.tar.gz` on Unix, `.zip` on Windows):

```text
dist/lynx-exporter-systemd_Linux_x86_64.tar.gz
dist/lynx-exporter-systemd_Linux_arm64.tar.gz
dist/lynx-exporter-systemd_Windows_x86_64.zip
dist/lynx-exporter-systemd_Darwin_x86_64.tar.gz
dist/lynx-exporter-systemd_Darwin_arm64.tar.gz
```

The same pattern is used for `lynx-exporter-docker`,
`lynx-exporter-nut`, and `lynx-exporter-smart`. SHA-256 sums are in
`dist/lynx-exporters_checksums.txt`.

Platforms: linux/amd64 and linux/arm64 (homelab hosts), plus
windows/amd64, darwin/amd64, and darwin/arm64. Builds use
`CGO_ENABLED=0`. GoReleaser injects
`github.com/sysatom/lynx/version.Buildtags` (the snapshot or tag
version) and `version.Buildstamp` (build date), the same package the
server image stamps.

### CI and a future tagged publish

`.github/workflows/release-exporters.yml` runs on `workflow_dispatch`
(snapshot) and on `v*` tags. Tag runs use `--skip=publish` and upload
the `dist/` artifacts as a workflow artifact. They do not create a
GitHub Release and do not create tags. Workflow permissions are
`contents: read` only.

When you later choose to cut a `v*` tag and publish exporter
binaries, check out that tag and run:

```bash
goreleaser release --clean --config .goreleaser-exporters.yaml
```

That needs a token with `contents: write` and creates a GitHub
Release in this private repository. A first `v*` tag will also
trigger the existing server image workflow
(`.github/workflows/docker.yml`). Exporter Docker images are not
built.

## Docker events exporter

`lynx-exporter-docker` heartbeats `source=docker` for process liveness and ingests Docker
*container* events (the Engine API request is filtered to
`type=container`).

It prefers the Docker Engine events API, using `DOCKER_HOST` when set,
otherwise the platform default (`unix:///var/run/docker.sock` on Unix,
`npipe:////./pipe/docker_engine` on Windows). If `LYNX_DOCKER_STDIN=1`
is set, or the API is unreachable, it reads `docker events --format "{{json .}}"`
JSON lines from stdin.

Only a finite set of actions is ingested; anything else is skipped:

| Docker action | Lynx type |
|---------------|-----------|
| `create` | `docker.container.created` |
| `start` | `docker.container.started` |
| `die` | `docker.container.died` |
| `oom` | `docker.container.oom_killed` |

Each item uses `source=docker` and
`external_id=<container-id>:<action>:<timestamp-ns>`. The payload keeps
catalog-friendly top-level fields (`Action`, `Name`, `ID`, `Type`) and
adds `Image`, optional `From`/`Scope`, promoted exit fields when Docker
sends them (`ExitCode`, `ExecDuration`, `Signal`), plus the full
`Attributes` map (labels, Compose keys, and other Actor attributes).
`OccurredAt` is taken from the Docker event timestamp.

```bash
# API (default when Docker is reachable)
LYNX_URL=http://127.0.0.1:6123 LYNX_TOKEN=... lynx-exporter-docker

# Stdin fallback
docker events --format "{{json .}}" | LYNX_DOCKER_STDIN=1 LYNX_URL=http://127.0.0.1:6123 LYNX_TOKEN=... lynx-exporter-docker
```

## systemd unit exporter

`lynx-exporter-systemd` polls `systemctl show` for an **explicit** unit
list and emits events on stable state changes. The first successful poll
is a silent baseline so a restart does not flood "still failed" events.
Transient `activating` / `deactivating` / `reloading` states are ignored
until the unit is `active`, `inactive`, or `failed`. Heartbeats use
`source=systemd`.

There is no default unit list (watching every unit on the system would
be noisy). Set `LYNX_SYSTEMD_UNITS`.

| Variable | Role |
|----------|------|
| `LYNX_SYSTEMD_UNITS` | Required. Comma-separated unit names, for example `docker.service,caddy.service,postgresql.service` |
| `LYNX_SYSTEMD_INTERVAL` | Poll interval; default `30s` |
| `LYNX_SYSTEMD_USER` | If `1`/`true`, pass `--user` to `systemctl` (user session units) |
| `LYNX_SYSTEMCTL_BIN` | `systemctl` path; default `systemctl` |
| `LYNX_CMD_TIMEOUT` | Command timeout; default `10s` |
| `LYNX_HOSTNAME` | Hostname stored in the payload and titles; default is the kernel hostname |

`systemctl show` is enough for units the running user can already see;
a privileged daemon is not required. For another user's system units,
run the exporter as root or as a user that can query those units.

| Lynx type | Severity | When |
|-----------|----------|------|
| `systemd.unit.failed` | error | Active state becomes `failed` (or `inactive`+`failed`) |
| `systemd.unit.recovered` | info | A previously failed unit becomes `active` |
| `systemd.unit.changed` | info | Other stable transitions (for example stopped) |

`source=systemd`. `external_id` and `Idempotency-Key` are
`<host>:<unit>:<type>:<active>:<sub>:<result>`. Payload fields include
`Unit`, `Hostname`, `ActiveState`, `SubState`, `Result`, `Description`,
`LoadState`, and previous states when known.

```bash
export LYNX_URL=http://127.0.0.1:6123
export LYNX_TOKEN=...
export LYNX_SYSTEMD_UNITS=docker.service,caddy.service,postgresql.service
lynx-exporter-systemd
```

Example systemd unit for the exporter itself (Linux):

```ini
[Unit]
Description=Lynx systemd unit exporter
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=LYNX_URL=http://127.0.0.1:6123
Environment=LYNX_TOKEN=replace-me
Environment=LYNX_SYSTEMD_UNITS=docker.service,caddy.service,postgresql.service
ExecStart=/usr/local/bin/lynx-exporter-systemd
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

A user-session exporter uses `LYNX_SYSTEMD_USER=1` and a user unit under
`~/.config/systemd/user/`.

## NUT UPS exporter

`lynx-exporter-nut` is the UPS half of the UPS/SMART exporter pair. It
polls `upsc <name>` for each configured UPS. The first poll is a silent
baseline. It emits on state changes only, plus an optional infrequent
reminder while the UPS stays on battery. Heartbeats use `source=nut`.
Requires Network UPS Tools (`upsc`) on the host.

| Variable | Role |
|----------|------|
| `LYNX_NUT_UPS` | Required. Comma-separated UPS names, for example `ups` or `ups@localhost` |
| `LYNX_NUT_INTERVAL` | Poll interval; default `30s` |
| `LYNX_NUT_RUNTIME_SECONDS` | Runtime-low threshold in seconds; default `300`. `0` disables |
| `LYNX_NUT_REMINDER` | Reminder while still on battery; default `15m`. `0` disables |
| `LYNX_UPSC_BIN` | `upsc` path; default `upsc` |
| `LYNX_CMD_TIMEOUT` | Command timeout; default `10s` |
| `LYNX_HOSTNAME` | Payload hostname override |

| Lynx type | Severity | When |
|-----------|----------|------|
| `nut.ups.on_battery` | warning | Status gains `OB`, or a reminder fires |
| `nut.ups.online` | info | Status returns to `OL` (no longer `OB`) |
| `nut.ups.low_battery` | error | Status gains `LB` |
| `nut.ups.runtime_low` | warning | `battery.runtime` first drops below the threshold |

Payload fields: `UPS`, `Hostname`, `Status`, `Charge`, `Runtime`, `Load`.

```bash
export LYNX_URL=http://127.0.0.1:6123
export LYNX_TOKEN=...
export LYNX_NUT_UPS=ups@localhost
lynx-exporter-nut
```

```ini
[Unit]
Description=Lynx NUT UPS exporter
After=network-online.target nut-server.service
Wants=network-online.target

[Service]
Type=simple
Environment=LYNX_URL=http://127.0.0.1:6123
Environment=LYNX_TOKEN=replace-me
Environment=LYNX_NUT_UPS=ups@localhost
ExecStart=/usr/local/bin/lynx-exporter-nut
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

## SMART disk exporter

`lynx-exporter-smart` is the disk-health half of the UPS/SMART pair. It
polls `smartctl --json=c -H -A <device>` for an explicit device list.
The first poll is a silent baseline. Temperature uses 2°C hysteresis
when recovering. Heartbeats use `source=smart`. Requires smartmontools
on the host.

Reading SMART data often needs extra privileges. Prefer a tight
`sudoers` rule or udev ACL rather than running the whole exporter as
root. `LYNX_SMART_SUDO=1` runs `sudo -n smartctl ...` (non-interactive;
fails if a password would be required). Secrets are never logged.

| Variable | Role |
|----------|------|
| `LYNX_SMART_DEVICES` | Required. Comma-separated devices, for example `/dev/sda,/dev/nvme0n1` |
| `LYNX_SMART_INTERVAL` | Poll interval; default `5m` (SMART is slower than unit/UPS polls) |
| `LYNX_SMART_TEMP_C` | Temperature threshold in °C; default `60`. `0` disables |
| `LYNX_SMART_SUDO` | If `1`/`true`, prefix the probe with `sudo -n` |
| `LYNX_SMARTCTL_BIN` | `smartctl` path; default `smartctl` |
| `LYNX_CMD_TIMEOUT` | Command timeout; default `15s` |
| `LYNX_HOSTNAME` | Payload hostname override |

| Lynx type | Severity | When |
|-----------|----------|------|
| `smart.disk.failed` | error | Overall `smart_status.passed` becomes false, or NVMe `critical_warning` is non-zero |
| `smart.disk.recovered` | info | Overall health returns to passed |
| `smart.disk.prefail` | error | A new ATA attribute with `when_failed=FAILING_NOW` appears |
| `smart.disk.temperature_high` | warning | Temperature first crosses the threshold |
| `smart.disk.temperature_recovered` | info | Temperature falls at least 2°C below the threshold |

Payload fields: `Device`, `Hostname`, `Passed`, `Temperature`, and
attribute fields on pre-fail events.

```bash
export LYNX_URL=http://127.0.0.1:6123
export LYNX_TOKEN=...
export LYNX_SMART_DEVICES=/dev/sda,/dev/nvme0n1
export LYNX_SMART_SUDO=1
lynx-exporter-smart
```

Example `sudoers` snippet (edit with `visudo`):

```
lynx ALL=(root) NOPASSWD: /usr/sbin/smartctl --json=c -H -A /dev/sda, /usr/sbin/smartctl --json=c -H -A /dev/nvme0n1
```

```ini
[Unit]
Description=Lynx SMART disk exporter
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=LYNX_URL=http://127.0.0.1:6123
Environment=LYNX_TOKEN=replace-me
Environment=LYNX_SMART_DEVICES=/dev/sda,/dev/nvme0n1
Environment=LYNX_SMART_SUDO=1
ExecStart=/usr/local/bin/lynx-exporter-smart
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

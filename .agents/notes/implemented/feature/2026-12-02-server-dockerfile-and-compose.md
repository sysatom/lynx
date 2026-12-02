# Lynx server Dockerfile and compose service

## Why

The repo had a compose file for PostgreSQL and Redis only. There was no
server Dockerfile, so operators still had to `go run` Lynx on the host.
The documented gap was to add a server image in the style of flowbot's
`deployments/Dockerfile`, adapted to Lynx.

## Decision

- Add `deployments/Dockerfile`: multi-stage `golang:1.27.4` builder and
  `alpine` runtime, `WORKDIR /opt/app`, `CGO_ENABLED=0` linux build of
  `cmd/lynx`, copy `public/` (static files are served from disk, not
  embedded), wget/ca-certificates/tzdata, OCI labels, health check on
  `http://127.0.0.1:6123/healthz`, entrypoint `/opt/app/lynx --config
  lynx.yaml`. This follows flowbot's layout and health-check style, but
  does not install flowbot's agent toolchain (Python, git, DCG, extra
  CLIs) and does not hard-code `GOARCH=amd64`.
- Add a root `.dockerignore` so the build context is not the whole
  working tree. flowbot has no root dockerignore; this is a Lynx
  convenience, not a behavior change.
- Extend `deployments/docker-compose.yaml` with a `lynx` service that
  builds that Dockerfile, waits for healthy Postgres and Redis, publishes
  `6123:6123`, requires `LYNX_MASTER_KEY`, and mounts
  `docs/reference/config.compose.yaml` (service hostnames `postgres` and
  `redis`). Host ports for Postgres and Redis stay published so the
  existing host-binary workflow still works.

## Gave up

Publishing a GHCR image or a CI docker job. The tree has no existing
image registry convention. Also a non-root runtime user; flowbot's
server image also runs as root.

## How we know

`docker build -f deployments/Dockerfile -t lynx:local .` produces an
image, and `docker compose -f deployments/docker-compose.yaml config`
resolves the lynx service when `LYNX_MASTER_KEY` is set.

# GitHub Actions workflow to publish the server image

## Why

Lynx now has `deployments/Dockerfile` and a compose service, but CI only
built Go binaries. Operators had no automated path to a published server
image.

## Decision

Add `.github/workflows/docker.yml` following flowbot's server image
workflow (`flowbot` `.github/workflows/docker.yml`):

- Trigger on push of `v*` tags only, not on every branch push.
- Build context is the repo root; Dockerfile is `deployments/Dockerfile`.
- Push to `ghcr.io/sysatom/lynx` with `docker/metadata-action` tags
  `{{version}}`, `{{major}}.{{minor}}`, and the raw tag ref.
- Pass `VERSION`, `BUILD_DATE`, and `VCS_REF` build args already
  accepted by the Dockerfile.
- Authenticate to GHCR with `GITHUB_TOKEN` and `packages: write` (no
  extra registry secret).
- After push, pull the semver tag (the `v` prefix stripped) and smoke
  test the binary, `public/` assets, `wget`, `lynx --help`, and
  `lynx --version` (build identity is stamped via `git describe` /
  `date` in the Dockerfile; see
  `2026-12-04-version-align-flowbot.md`).

QEMU and Buildx are set up as in flowbot, without an explicit
`platforms` list, so the published image is the runner's linux/amd64.

## Gave up

Building on every push/PR without pushing, `workflow_dispatch`, and a
multi-arch manifest. Those are not how flowbot publishes the server
image.

## How we know

`go tool task lint` (including actionlint) accepts the workflow.

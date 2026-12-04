# Exporter release packaging

## Why

Bundled exporters (`docker`, `systemd`, `nut`, `smart`) could be built
one binary at a time with `go tool task build:exporter:*`, but there
was no multi-platform release layout, checksums, or a safe CI path.
Operators still need Linux amd64/arm64 binaries for homelab hosts.
Lynx is private and pre-1.0; a first `v*` tag was declined, so this
work adds packaging machinery only.

## Decision

- Follow flowbot's GoReleaser v2 style (checksums, changelog filters,
  `goreleaser release --snapshot --clean`, GitHub Actions with
  goreleaser-action v7 and v2.14.1) without vendoring flowbot, adding
  it to `go.mod`, or copying its module path, branding, or license text.
- One config, `.goreleaser-exporters.yaml`, builds all four CLIs under
  `cmd/exporter/*`. The Lynx server image stays on the existing
  `.github/workflows/docker.yml` tag path.
- Platforms: linux/amd64 and linux/arm64 first; also windows/amd64,
  darwin/amd64, and darwin/arm64. windows/arm64 is omitted. `CGO_ENABLED=0`.
- Archive names use uname-style labels, for example
  `lynx-exporter-systemd_Linux_x86_64.tar.gz` and
  `lynx-exporter-systemd_Windows_x86_64.zip`. Flowbot ships raw
  binaries; Lynx uses tar.gz/zip so a Windows snapshot writes named
  files into `dist/` that match the checksum list. One archive stanza
  per exporter so four binaries for the same OS/arch are not packed
  into a single tarball. Checksums land in
  `lynx-exporters_checksums.txt`. `/dist/` is gitignored.
- Version injection matches the server image:
  `github.com/sysatom/lynx/version.Buildtags` and `version.Buildstamp`.
- Task targets `dist:exporters` and `release:exporters` call
  `goreleaser` v2.14.1 on `PATH`. GoReleaser is not added to `go.mod`,
  so ordinary lint/test CI jobs do not download its tool graph.
  Install with `go install github.com/goreleaser/goreleaser/v2@v2.14.1`
  (prefix `GOPROXY=https://proxy.golang.org,direct` when the global
  proxy is `off`; `go run` cannot fetch the module under `GOPROXY=off`).
  No Docker is required for the binary dry-run.
- CI (`.github/workflows/release-exporters.yml`) is
  `workflow_dispatch` plus `v*` tags only. Tag runs use
  `--skip=publish` and upload `dist/` artifacts. CI never creates a
  git tag or a GitHub Release. A future publish is a documented
  manual `goreleaser release --clean` after an intentional tag.

## How we know

A local `go tool task dist:exporters` snapshot was run on yuan-pc
(GoReleaser v2.14.1, snapshot `0.0.0-SNAPSHOT-2905c43`). It wrote 20
archives under `D:\Projects\lynx\dist\` plus
`lynx-exporters_checksums.txt`; checksum names match the files.
`version.Buildtags` in a stamped Windows binary contains
`0.0.0-SNAPSHOT-2905c43`. `go tool task lint:action` and `oxlint ./public`
passed. Nothing was committed, pushed, or tagged.

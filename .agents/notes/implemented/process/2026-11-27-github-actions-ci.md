# GitHub Actions CI

## Decision

CI mirrors flowbot’s task entrypoints: `go tool task lint|test|build:all|gosec|secure` on Go 1.27.4, with oxlint for `public/`. Workflows live in `.github/workflows/build.yml` (lint, test, build, secure jobs). Toolchain and linters are pinned via the `go.mod` `tool` block.

## Trade-offs

- No Docker BDD job yet; `tests/specs` stay Skip-unless-`LYNX_BDD=1`.
- Toolchain pins via `go.mod` `tool` block so CI and local share versions.

## Success

Push/PR runs green with the same commands documented in root `AGENTS.md`.

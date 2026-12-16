# GitHub webhook BDD fixture path

## Why

`tests/specs` GitHub webhook acceptance failed in CI: `githubWebhookPayload`
opened `internal/server/testdata/github/…`, but the official octokit samples
live next to the mapper unit tests at
`internal/server/oauth/github/testdata/`.

## Decision

Point the BDD helper at `internal/server/oauth/github/testdata/` (same
fixtures as `map_test.go`). Keep one fixture home; do not duplicate under
`internal/server/testdata/github/`.

## Gave up

Nothing. The wrong path was a stale assumption from the connector BDD note.

## How we know

`os.ReadFile` on `issues_opened.json` (and the other names the GitHub
Describe uses) succeeds from `tests/specs` via `repoDir()`. Full
`go tool task test:specs` needs Docker for the ephemeral stack.

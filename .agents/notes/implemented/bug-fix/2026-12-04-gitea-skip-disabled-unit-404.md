# Gitea skips disabled Issues/PRs unit 404

## Why

Gitea answers `GET .../issues?type=issues|pulls` with HTTP 404 when
the Issues or Pull Requests unit is off, when issues use an external
tracker, or when a mirror has no local pulls. The connector treated
that as a hard poll failure, so one disabled unit (or one mirror in
`repos`) aborted every other configured repository.

## Decision

`fetchKind` treats HTTP 404 as an empty page for that repo/kind and
continues. Other non-2xx statuses still fail the poll.

## Gave up

Probing repo unit flags first, or distinguishing "repo missing" from
"unit disabled" (both are 404). A typo'd `owner/name` now looks like a
quiet no-op for that entry instead of a loud error.

## How we know

`TestConnector_Poll_SkipsDisabledIssueAndPullUnits` baselines a repo
whose issues unit 404s and whose pulls unit still works, then emits a
new pull without failing the poll. A second case confirms pulls-only
404 is also skipped.

# Developer-guide exporters section

## Why

The documentation tier table in `docs/AGENTS.md` assigned exporters to
`docs/developer-guide/`, but that directory only had break-glass and
reverse-proxy pages, and the tier cell was not a link. The contract
lived in `cmd/exporter/README.md`, and the user-guide ingest page
pointed there.

## Decision

Add `docs/developer-guide/exporters.md` from the actual exporter code
and existing docs (the `pkg/exporter.Client` contract, how to add a
CLI, and the Docker events exporter's env, API/stdin sources, and
mapped actions). Add `docs/developer-guide/README.md` as the directory
index so the tier table can link like the user guide. Point
`docs/user-guide/ingest.md` and `cmd/exporter/README.md` at the new
page instead of restating the contract.

## Gave up

Writing a "local dev" page just because the old owns-column mentioned
it. Nothing in the tree described a separate local-dev guide.

## How we know

The developer-guide index lists exporters, break-glass, and reverse
proxy. `docs/AGENTS.md` links to that index. The exporters page matches
`cmd/exporter/docker` and `pkg/exporter`.

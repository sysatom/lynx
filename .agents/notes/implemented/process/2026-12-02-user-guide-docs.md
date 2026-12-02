# Operator user guide directory

## Why

`docs/AGENTS.md` lists `docs/user-guide/` as the tier that owns
operator-facing behavior, but the directory did not exist. No other
doc in this repo linked to a specific user-guide page; the missing
piece was the tier itself.

## Decision

Add `docs/user-guide/README.md` as the index and six guides that
describe shipped behavior only: getting started (compose and host
binary, setup, sign-in), events, pipelines, notifications, ingest and
tokens (including exporters and optional MCP), and connectors (with a
pointer to the architecture connector table and the GitHub reverse-proxy
note). The documentation-tier table now links to the index. The root
README quick start points at the same index.

Developer-guide pages (break-glass, reverse proxy) stay where they are
and are linked, not copied.

## Gave up

Inventing pages for unpublished features, and cloning flowbot's
user-guide set (workflows, blueprints, discovery, and so on), which
Lynx does not implement.

## How we know

Every path named from `docs/AGENTS.md` and `docs/user-guide/README.md`
is a file in the tree. The pages only describe UI, APIs, and config
keys that already exist.

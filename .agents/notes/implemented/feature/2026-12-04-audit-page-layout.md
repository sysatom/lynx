# Audit page layout alignment

## Why

The Audit table sat on the gray page background, the Filter control
used a quieter outline button, action badges could wrap, and 36-character
UUIDs filled Actor and Target cells. The page needed to follow the same
card, filter, and typography patterns as Events and Pipelines.

## Decision

Reuse `.card` and `.card.events-filter` with `btn-primary` Filter (plus
Clear when a filter is active). Table times use `Time` plus
`data-local-offset` in the header (visually `TIME (GMT+8)` in GMT+8
browsers) and a new `data-local="clock"` cell format with seconds and
no zone suffix, styled with `.event-when` (sans-serif, tabular-nums,
nowrap) rather than monospace `.event-time`.

Action badges use `.code-chip.audit-action` with `white-space: nowrap`
to override `.code-chip { overflow-wrap: anywhere }`. Target type is a
muted `.audit-target-kind` tag so `pipeline` + `error` is not read as
an error message. Canonical UUIDs render as `6d354a25…58fe` with the
full id in `title` and click-to-copy via `lynxCopyAuditID` (same
Copied feedback as other copy buttons). Empty context is a muted em
dash, like DLQ empty cells. Results display as `Success` / `Failure`.
The retention line is 12px muted text on `.audit-retention`.

The panel has no username field, so Actor stays a shortened user id
when it is a UUID.

Classes stay semantic (no Tailwind utility names). `app.css` forbids
reintroducing a utility framework.

## Gave up

Hardcoding the header as `TIME (GMT+8)` would ignore the viewer's
timezone. Joining a display name for Actor was skipped because the
single panel user has no username column.

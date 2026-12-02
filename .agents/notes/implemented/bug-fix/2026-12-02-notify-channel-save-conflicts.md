# Notify channel save no longer silently upserts or 500s on name clash

## Why

The Notifications page presents New channel and Edit as distinct actions,
but `POST /api/v1/notify/channels` without an id still upserted on name.
Creating a channel with a name already in use quietly overwrote that
row. Renaming a channel to a taken name hit the unique constraint and
returned 500. Omitting `enabled` also defaulted to false, which could
disable a channel on a partial API update.

The Auth page Revoke button called `DELETE /api/v1/tokens/:id`. A missing
id (double-submit or a stale row) surfaced as 500 because
`DeleteOneID` returns NotFound.

The image HEALTHCHECK probed `/healthz`, which counts events and reads
the outbox. `/readyz` is the cheap dependency ping and is the better
probe for a container health check.

## Decision

Create is insert-only. A duplicate name on create or rename returns
409. A missing id on update still returns 404. When `enabled` is
omitted, create defaults to true and update keeps the stored value.
`DeleteAPIToken` reports whether a row existed; the handler returns 404
when it did not. The list API encodes redacted config as a JSON object,
not `encoding/json.RawMessage` inside a `fiber.Map`. The image and Compose Lynx service healthchecks use `/readyz`.

The previous undocumented upsert-by-name behaviour of a POSTed create
is no longer supported; clients should update by id after listing
channels.

## Gave up

Splitting create and update into two routes, the way pipelines already
do. One POST plus an optional id still matches the new form.

## How we know

`TestNotifyChannelNameConflict_CreateAndRename` and
`TestNotifyChannelEnabled_OmitsKeepFallback` cover the handler helpers.
`TestNotifyChannelConfigView_RedactsPasswordAndDecodesObject` and
`TestFiberJSON_NotifyChannelConfigEncodesAsObject` cover list encoding
and password redaction.

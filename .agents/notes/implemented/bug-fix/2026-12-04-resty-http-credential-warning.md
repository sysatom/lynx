# Silence resty's HTTP credential warning

## Why

Connectors, notify delivery, and pipeline `http_request` share
`httpx.Resty`. Homelab endpoints are plain HTTP on the LAN and send
Basic Auth or bearer tokens. Resty logs
`WARN RESTY Using sensitive credentials in HTTP mode is not secure`
on every such request. That is noise for this deployment, not a
misconfiguration.

## Decision

`httpx.Resty` calls `SetLoggerWarnLevel(true)`, which sets resty's
`disableWarn` flag. The warning is the only message that flag gates.
Auth headers and the requests themselves are unchanged.

## Gave up

Switching every LAN endpoint to HTTPS, or replacing `SetBasicAuth` /
`SetAuthToken` with a raw `Authorization` header so resty never sees
credentials. Both hide the same fact instead of stating it once.

## How we know

`TestResty_Constructs` asserts `IsDisableWarn`. Connector and notify
clients are built from `httpx.Resty`, so they inherit the flag.

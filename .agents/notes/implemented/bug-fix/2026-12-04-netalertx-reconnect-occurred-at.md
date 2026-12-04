# NetAlertX reconnect used a stale LastConnection edge

Date: 2026-12-04

The NetAlertX BDD fake's `SetStatus` flipped `devStatus` only. Real
NetAlertX refreshes `devLastConnection` when a device comes online;
that field is both `OccurredAt` and the ExternalID edge for
`device.connected`.

Leaving it at the suite-start baseline (one hour ago) still let Poll
emit a reconnect item, but `/api/v1/events` returns the newest 50 by
`OccurredAt`. After earlier connector specs fill that page with
recent Events, `waitForType(...connected...)` never sees the buried
row — while `device.disconnected` (OccurredAt = poll time) still
passes. Isolation runs pass because few Events exist.

`SetStatus(..., "online")` now stamps `devLastConnection` to now.
The unit transition test covers disconnect then reconnect and asserts
a fresh OccurredAt.

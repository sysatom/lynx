# Notify quiet hours, digest, and storm suppression

## Why

External notify channels could fire in bursts overnight with no way to
hold them or summarize duplicates. Operators needed quiet hours, a
digest, and short-term storm suppression without a full on-call engine.

## Decision

- Singleton `notify_settings` (id `default`) stores quiet hours
  (enabled, start, end, IANA timezone) and storm rules (enabled,
  window seconds, max immediate per channel+title). Defaults: quiet
  off, storm on with max 1 per 60s, timezone UTC.
- Quiet hours and storm apply only to webhook / ntfy / email. In-app
  (named channel or empty channel id) stays immediate. Channel Test
  still calls `deliver` and ignores governance.
- Held items go to `notify_holds` (durable). Immediate sends that
  count toward storm limits go to `notify_deliveries`. A one-minute
  `notifyFlushLoop` flushes quiet holds when outside the window and
  storm holds older than the window, as one digest per channel via
  `deliver` (so digests are not re-held).
- Settings UI is Delivery rules on Notifications, below Channels and
  Notices, as a collapsed-by-default card accordion (closed row:
  `Quiet hours: On/Off` and `Storm suppression: On/Off` with status
  dots). Expanding it shows the settings form in the same card, with
  dividers; API is `GET/POST /api/v1/notify/settings`.
  Quiet hours (start/end/timezone) are primary; storm fields sit under
  a hairline as secondary. Subordinate fields collapse while the switch
  is off; Save stays muted until the form is dirty. Edge rules live in
  `FieldTip` tooltips. Section collapse does not change whether rules
  apply. No equal-weight two-column grid.

## How we know

`go test ./pkg/notify ./internal/views ./internal/server ./internal/store` and
`go tool task lint`.

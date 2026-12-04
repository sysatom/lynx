# Notify channel test send

## Why

A newly saved webhook, ntfy, or email channel could only be checked by
waiting for a pipeline to run. There was no way to probe the
destination from the channel form.

## Decision

- The channel dialog has a **Test** button. It POSTs the current form
  values to `POST /api/v1/notify/channels/test` and sends a fixed
  probe (`Lynx test` / `This is a test notification from Lynx.`)
  through `notify.Service.Test`, which calls the same `deliver`
  path as `Notify`. The channel does not need to be saved first.
- Each row in the Channels list Actions column also has **Test**,
  which POSTs `/api/v1/notify/channels/:id/test`. That handler
  loads the stored channel (so an email test uses the saved
  password, not the redacted list payload) and calls the same
  `Service.Test`. The list shows `Sent.` or the delivery error in
  a status alert above the table.
- Test skips the 2s send throttle and the Enabled check, so a
  disabled channel (or a second click) still reaches the destination.
  Email password handling matches Save: a blank field keeps the
  stored password when an id is present.
- The form shows `Sent.` or the delivery error (HTTP 502 with the
  deliver error text). An in-app test inserts a normal notice.
- Webhook and ntfy tests use the notify HTTP client, not the
  `http_request` private-network policy, because production channel
  delivery does not use that policy either.

## How we know

`go test ./pkg/notify ./internal/views ./internal/server` and
`go tool task lint`.

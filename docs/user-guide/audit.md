# Audit

The Audit page records sensitive panel actions so you can see who did
what if the panel is later exposed through a reverse proxy or a
private overlay network. Lynx does not change bind or authentication
defaults as part of this log.

## What is recorded

Each row has a time, actor (the signed-in user id when known), action,
target type/id/name, result (`success` or `failure`), client IP, a
truncated user-agent, and a short context (for example login method
`totp` or `recovery`, or a notify channel kind). Passwords, TOTP
secrets, raw API tokens, HMAC secrets, and channel credentials are
never stored.

Recorded actions:

- `login` — password failure, lockout, or a completed sign-in after
  TOTP or a recovery code. Failed logins do not add
  account-enumeration detail beyond what the login API already
  returns (`invalid credentials`).
- `totp.verify` — login TOTP or recovery-code check (the code itself
  is not stored).
- `totp.setup` — setup TOTP verification.
- `token.create`, `token.update`, `token.delete`
- `pipeline.create`, `pipeline.update`, `pipeline.delete`,
  `pipeline.enable`, `pipeline.disable`
- `channel.create`, `channel.update`, `channel.delete`

A failure to write an audit row is logged and does not block the
original action.

## Using the page

Open **Audit** in the top navigation (also linked from the footer).
Filter by action and result, newest first, and load more for older
rows. This is an infrequent operations page; it is not a live Events
inbox.

Retention is `retention.audit_days` in `lynx.yaml` (default 90) and
runs in the same hourly retention loop as Events.

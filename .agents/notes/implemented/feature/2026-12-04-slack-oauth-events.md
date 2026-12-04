# Slack OAuth and Events API ingest

Lynx can install a Slack app via OAuth v2 (bot token) from the Apps page
and ingest a practical set of Events API deliveries as RawEvents with
source `slack`.

- Config: `connectors.slack` (`enabled`, `client_id`, `client_secret`,
  `signing_secret`, `redirect_url`, optional `scopes`). An empty
  signing secret rejects unsigned posts with HTTP 401, including the
  URL verification challenge.
- OAuth: `/api/v1/oauth/slack/start` and `/callback`, CSRF state cookie
  `lynx_oauth_state_slack`, bot scopes defaulting to mentions,
  conversation history/read, reactions, and `team:read`. Tokens are
  sealed and stored with provider `slack`, same as GitHub.
- Events: `POST /api/v1/oauth/slack/webhook` verifies `v0` HMAC
  signatures and five-minute timestamp skew, answers
  `url_verification`, and maps mentions, user messages, reactions,
  channel created/archived/unarchived/renamed/deleted, and membership
  join/leave. Bot echoes and noisy subtypes are dropped.
- Apps and Events list the Slack source icon (Simple Icons Slack mark)
  and Connect / Reconnect / Unlink actions parallel to GitHub.

# Trello OAuth 1.0a and webhook ingest

Lynx can authorize a Trello account via official OAuth 1.0a from the
Apps page and ingest a practical set of board webhook actions as
RawEvents with source `trello`.

- Config: `connectors.trello` (`enabled`, `api_key`, `app_secret`,
  `redirect_url`, `webhook_url`, optional `expiration`, optional
  `board_ids`). An empty app_secret or webhook_url rejects unsigned
  posts with HTTP 401.
- OAuth 1.0a (not the fragment `/1/authorize` token flow, and not
  OAuth 2.0 3LO) so the server callback never scrapes a URL hash and
  a homelab install can request a never-expiring token.
- After connect, Lynx registers webhooks on the authorized member and
  on each open board (or board_ids). New boards seen as `createBoard`
  get a hook automatically. Unlink deletes Lynx hooks and revokes the
  token.
- Events: card lifecycle, comments, checklist item state, lists,
  board rename/create, membership. Position-only moves and labels are
  skipped.

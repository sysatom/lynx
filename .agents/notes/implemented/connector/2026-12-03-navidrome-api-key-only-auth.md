# Navidrome: API-key-only auth

Date: 2026-12-03

gosec flagged the Navidrome client's `crypto/md5` use (G401/G501).
That MD5 was not a Lynx choice: classic Subsonic token auth defines
`t = md5(password + salt)`, so swapping in a stronger hash would
break the protocol, and the only other password mode the protocol
offers sends the password itself (`p`), which is worse. Rather than
suppress the finding, this change removes password auth entirely.

The connector now sends only OpenSubsonic API key auth
(`u` + `apiKey`), which it already supported and preferred.
`NavidromeConfig.Password` is deleted, `New` requires `api_key`,
and the classic token parameters (`t`, `s`) are gone.

What we gave up: operators who configured only a Navidrome password
must set an API key instead (see `api_key` /
`${LYNX_NAVIDROME_API_KEY}` in `docs/reference/config.yaml`). A
leftover `password:` key in `lynx.yaml` is ignored by the config
loader, and the connector fails fast with
`navidrome: api_key is required`. Per the pre-1.0 stance, no
compatibility shim keeps the password field alive.

How we know it worked: no `crypto/md5` remains in the repo,
`go tool task gosec` reports `Issues: 0` with no suppressions for
this connector, and the Navidrome, config, and server connector
tests pass with `go tool task lint` clean.

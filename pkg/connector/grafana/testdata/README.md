# Grafana fixtures

`alerts.json` follows Grafana's built-in Alertmanager API
`GET /api/alertmanager/grafana/api/v2/alerts`, an array of Alertmanager
v2 gettableAlert objects (fingerprint, status.state, labels,
annotations, startsAt, endsAt). Auth is a Grafana service-account
Bearer token. Names and fingerprints are fictional. The connector
treats `active` and `suppressed` as firing; a previously firing
fingerprint that disappears or is no longer in that set is resolved.

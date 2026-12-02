# Homepage-wave polling connectors

Date: 2026-12-03

Lynx already covered the pollable services on the homelab homepage
that had stable vendor APIs in the first two waves (Miniflux / Rss
Reader, Karakeep and Shiori / Bookmark, Memos, Transmission, Gitea,
Kanboard, Firefly III, Drone, Trilium, NocoDB, Uptime Kuma, NetAlertX,
Wakapi). GitHub stays OAuth plus webhook, not a poller.

This change adds polling connectors for the remaining homepage
services that expose a stable, discrete event API at the same grade:

- Komga: `POST /api/v1/books/list` and `POST /api/v1/series/list`
  (`sort=createdDate,desc`, `X-API-Key`) → `komga.book.created`,
  `komga.series.created`. ExternalID `book:<id>` / `series:<id>`.
  OccurredAt is `created`. Time watermark via PollTimeRecords.
- MeTube: `GET /history` `done` array → `metube.download.finished`
  (`status=finished`) and `metube.download.failed` (`status=error` or
  a non-empty error). Queue and pending rows are ignored.
  ExternalID `download:<id>:<timestamp>`. Optional basic auth.
- Navidrome: OpenSubsonic `GET /rest/getAlbumList2.view?type=newest&f=json`
  with API key (`u`+`apiKey`) or classic token auth (`u`+`t`+`s`) →
  `navidrome.album.added`. ExternalID `album:<id>`. OccurredAt is
  `created`. Now-playing / scrobbles are not events.
- Duplicati: `POST /api/v1/auth/login` then `GET /api/v1/backups`.
  A job emits at most the latest run per poll, when
  `LastBackupFinished` / `LastErrorDate` changes.
  `duplicati.backup.completed` or `duplicati.backup.failed` when
  `LastErrorDate` is at or after that finish. ExternalID
  `backup:<id>:<occurred>`. Requires Duplicati's v1 API (2.1+).
- n8n: `GET /api/v1/executions` (`X-N8N-API-KEY`) → terminal
  executions only (`success`, `error`/`crashed`, `canceled`).
  ExternalID `execution:<id>`. OccurredAt is `stoppedAt`.
- Grafana: `GET /api/alertmanager/grafana/api/v2/alerts` with a
  service-account token. `active`/`suppressed` is firing;
  a previously firing fingerprint that leaves that set is resolved.
  First sighting is silent. ExternalID
  `alert:<fingerprint>:{firing|resolved}:<unix>`.
- Prometheus: official `GET /api/v1/alerts`. Only `state=firing`
  is firing; `pending` is silent. Same disappear-to-resolved rule.
  ExternalID `alert:<sorted labels>:{firing|resolved}:<unix>`.
  Optional basic auth.
- Flowbot: `GET /service/automate/pipeline/list` and
  `.../pipeline/runs/:name`, plus the workflow equivalents, with
  Bearer / `X-AccessToken`. Lynx does not import the Flowbot module.
  Pipeline status 2/3/4 → succeeded/canceled/failed; workflow status
  2/3 → succeeded/failed. In-progress runs are ignored. Separate
  last_id watermarks because the IDs live in different tables.
  ExternalID `pipeline-run:<id>` / `workflow-run:<id>`.

Homepage tiles that were already a Lynx connector (including
Bookmark → Karakeep/Shiori and Rss Reader → Miniflux) were not
duplicated. Services without a stable pollable event API were left
unimplemented; the reasons are in the change report, not restated
here as product promises.

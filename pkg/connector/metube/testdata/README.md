# MeTube fixtures

`history.json` follows the `GET /history` object documented in
alexta69/metube (`done`, `queue`, and `pending` arrays of DownloadInfo
rows). The field set matches the public example in
https://github.com/alexta69/metube/issues/549 (id, title, url,
quality, format, status, size, timestamp, error, filename). Titles,
IDs, and the error text are fictional; timestamp is Unix nanoseconds
as in that example.

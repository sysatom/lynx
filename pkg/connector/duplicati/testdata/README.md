# Duplicati fixtures

`backups.json` follows `GET /api/v1/backups` (an array of objects with
a `Backup` property). Auth is `POST /api/v1/auth/login` with
`{"Password":"..."}` returning `AccessToken`, as documented in
Duplicati's server authentication model. Metadata keys
`LastBackupStarted`, `LastBackupFinished`, `LastBackupDuration`,
`LastErrorDate`, and `LastErrorMessage` are the standard job metadata
fields Duplicati exposes on that list. Names and messages are fictional.

# Break-glass auth reset

If TOTP and recovery codes are lost:

1. Stop the lynx process.
2. Connect to PostgreSQL and run:

```sql
DELETE FROM sessions;
DELETE FROM users;
```

3. Ensure `LYNX_MASTER_KEY` is set.
4. Start lynx and open `/app/setup` to create a new owner, TOTP secret, recovery codes, and bootstrap ingest token.

Rotating the master key invalidates sealed TOTP/OAuth secrets.

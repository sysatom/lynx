# Ent schemas

Source of truth for the database schema. Generate into `../gen`:

```bash
go tool task ent
```

Facades in `internal/store` wrap `gen.Client`. Never edit `../gen` by hand.

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateAPITokenColumns prepares existing api_tokens tables for the
// note, allowed_sources, and scope fields before Schema.Create. Ent
// can add NOT NULL columns without a usable SQL default, so populated
// tables fail with SQLSTATE 23502 until nulls are replaced (or the
// column is added with a temporary default). Existing rows get scope
// ingest so they keep working as ingest tokens.
func migrateAPITokenColumns(ctx context.Context, db *sql.DB) error {
	exists, err := tableExists(ctx, db, "api_tokens")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if err := ensureAPITokenNote(ctx, db); err != nil {
		return err
	}
	if err := ensureAPITokenAllowedSources(ctx, db); err != nil {
		return err
	}
	return ensureAPITokenScope(ctx, db)
}

func ensureAPITokenNote(ctx context.Context, db *sql.DB) error {
	has, err := columnExists(ctx, db, "api_tokens", "note")
	if err != nil {
		return err
	}
	if !has {
		// Schema.Create adds varchar with Default "".
		return nil
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE api_tokens SET note = '' WHERE note IS NULL
	`); err != nil {
		return fmt.Errorf("backfill api_tokens.note: %w", err)
	}
	return nil
}

func ensureAPITokenAllowedSources(ctx context.Context, db *sql.DB) error {
	has, err := columnExists(ctx, db, "api_tokens", "allowed_sources")
	if err != nil {
		return err
	}
	if !has {
		if _, err := db.ExecContext(ctx, `
			ALTER TABLE api_tokens
			ADD COLUMN allowed_sources jsonb NOT NULL DEFAULT '[]'::jsonb
		`); err != nil {
			return fmt.Errorf("add api_tokens.allowed_sources: %w", err)
		}
		if _, err := db.ExecContext(ctx, `
			ALTER TABLE api_tokens ALTER COLUMN allowed_sources DROP DEFAULT
		`); err != nil {
			return fmt.Errorf("drop api_tokens.allowed_sources default: %w", err)
		}
		return nil
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE api_tokens
		SET allowed_sources = '[]'::jsonb
		WHERE allowed_sources IS NULL
	`); err != nil {
		return fmt.Errorf("backfill api_tokens.allowed_sources: %w", err)
	}
	return nil
}

func ensureAPITokenScope(ctx context.Context, db *sql.DB) error {
	has, err := columnExists(ctx, db, "api_tokens", "scope")
	if err != nil {
		return err
	}
	if !has {
		if _, err := db.ExecContext(ctx, `
			ALTER TABLE api_tokens
			ADD COLUMN scope varchar NOT NULL DEFAULT 'ingest'
		`); err != nil {
			return fmt.Errorf("add api_tokens.scope: %w", err)
		}
		if _, err := db.ExecContext(ctx, `
			ALTER TABLE api_tokens ALTER COLUMN scope DROP DEFAULT
		`); err != nil {
			return fmt.Errorf("drop api_tokens.scope default: %w", err)
		}
		return nil
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE api_tokens
		SET scope = 'ingest'
		WHERE scope IS NULL OR btrim(scope) = ''
	`); err != nil {
		return fmt.Errorf("backfill api_tokens.scope: %w", err)
	}
	return nil
}

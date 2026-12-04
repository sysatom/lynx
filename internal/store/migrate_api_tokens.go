package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateAPITokenColumns prepares existing api_tokens tables for the
// note and allowed_sources fields before Schema.Create. Ent adds those
// NOT NULL columns without a usable SQL default for JSON, so populated
// tables fail with SQLSTATE 23502 until nulls are replaced (or the
// column is added with a temporary default).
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
	return ensureAPITokenAllowedSources(ctx, db)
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

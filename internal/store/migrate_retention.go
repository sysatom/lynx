package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateRetentionColumns prepares existing tables for columns added
// for list projection and outbox claiming before Schema.Create.
func migrateRetentionColumns(ctx context.Context, db *sql.DB) error {
	if err := ensureEventUpstreamURL(ctx, db); err != nil {
		return err
	}
	return ensureOutboxClaimedAt(ctx, db)
}

func ensureEventUpstreamURL(ctx context.Context, db *sql.DB) error {
	exists, err := tableExists(ctx, db, "events")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	has, err := columnExists(ctx, db, "events", "upstream_url")
	if err != nil {
		return err
	}
	if !has {
		if _, err := db.ExecContext(ctx, `
			ALTER TABLE events
			ADD COLUMN upstream_url varchar NOT NULL DEFAULT ''
		`); err != nil {
			return fmt.Errorf("add events.upstream_url: %w", err)
		}
		if _, err := db.ExecContext(ctx, `
			ALTER TABLE events ALTER COLUMN upstream_url DROP DEFAULT
		`); err != nil {
			return fmt.Errorf("drop events.upstream_url default: %w", err)
		}
		return nil
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE events SET upstream_url = '' WHERE upstream_url IS NULL
	`); err != nil {
		return fmt.Errorf("backfill events.upstream_url: %w", err)
	}
	return nil
}

func ensureOutboxClaimedAt(ctx context.Context, db *sql.DB) error {
	exists, err := tableExists(ctx, db, "outbox_messages")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	has, err := columnExists(ctx, db, "outbox_messages", "claimed_at")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	if _, err := db.ExecContext(ctx, `
		ALTER TABLE outbox_messages ADD COLUMN claimed_at timestamptz
	`); err != nil {
		return fmt.Errorf("add outbox_messages.claimed_at: %w", err)
	}
	return nil
}

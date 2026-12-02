package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateStoredIconsToSource adjusts existing databases to the current
// schema: events.icon is renamed to events.source (it is not added as a
// second column), then the values are replaced with the real RawEvent
// source. raw_events.icon is dropped. Fresh databases have no events
// table yet; Schema.Create builds events with source and without icon.
// This runs before Schema.Create so Ent does not try to add a NOT NULL
// source column beside a leftover icon column.
func migrateStoredIconsToSource(ctx context.Context, db *sql.DB) error {
	exists, err := tableExists(ctx, db, "events")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if err := renameEventsIconToSource(ctx, db); err != nil {
		return err
	}
	if err := backfillEventsSource(ctx, db); err != nil {
		return err
	}
	// A previous add-column path used DEFAULT ''. Rename of the old
	// NotEmpty icon column has no default. DROP DEFAULT is a no-op when
	// none is set.
	if _, err := db.ExecContext(ctx, `ALTER TABLE events ALTER COLUMN source DROP DEFAULT`); err != nil {
		return fmt.Errorf("drop events.source default: %w", err)
	}
	if err := dropColumnIfExists(ctx, db, "events", "icon"); err != nil {
		return err
	}
	return dropColumnIfExists(ctx, db, "raw_events", "icon")
}

// renameEventsIconToSource renames events.icon → events.source when that
// is the current shape. If both columns exist (an earlier add-then-drop
// attempt), source is kept and icon is dropped later. If somehow neither
// exists on a populated table, source is added so Schema.Create will not
// attach a NOT NULL column with no backfill.
func renameEventsIconToSource(ctx context.Context, db *sql.DB) error {
	hasSource, err := columnExists(ctx, db, "events", "source")
	if err != nil {
		return err
	}
	hasIcon, err := columnExists(ctx, db, "events", "icon")
	if err != nil {
		return err
	}
	switch {
	case hasIcon && !hasSource:
		if _, err := db.ExecContext(ctx, `ALTER TABLE events RENAME COLUMN icon TO source`); err != nil {
			return fmt.Errorf("rename events.icon to source: %w", err)
		}
		return nil
	case hasSource:
		return nil
	default:
		if _, err := db.ExecContext(ctx, `ALTER TABLE events ADD COLUMN source varchar NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add events.source: %w", err)
		}
		return nil
	}
}

func backfillEventsSource(ctx context.Context, db *sql.DB) error {
	// After a rename the column still holds old icon labels (e.g. "ping"),
	// which are not sources. Always overwrite from RawEvent.Source when a
	// matching row exists. Do not copy leftover icon values into source.
	rawExists, err := tableExists(ctx, db, "raw_events")
	if err != nil {
		return err
	}
	if rawExists {
		if _, err := db.ExecContext(ctx, `
			UPDATE events AS e
			SET source = r.source
			FROM raw_events AS r
			WHERE e.raw_event_id = r.id
			  AND r.source <> ''
		`); err != nil {
			return fmt.Errorf("backfill events.source from raw_events: %w", err)
		}
		if _, err := db.ExecContext(ctx, `
			UPDATE events AS e
			SET source = split_part(e.type, '.', 1)
			WHERE split_part(e.type, '.', 1) <> ''
			  AND NOT EXISTS (
				SELECT 1 FROM raw_events AS r
				WHERE r.id = e.raw_event_id AND r.source <> ''
			  )
		`); err != nil {
			return fmt.Errorf("backfill events.source from type: %w", err)
		}
		return nil
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE events
		SET source = split_part(type, '.', 1)
		WHERE split_part(type, '.', 1) <> ''
	`); err != nil {
		return fmt.Errorf("backfill events.source from type: %w", err)
	}
	return nil
}

func tableExists(ctx context.Context, db *sql.DB, table string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name = $1
	`, table).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("check table %s: %w", table, err)
	}
	return n > 0, nil
}

func columnExists(ctx context.Context, db *sql.DB, table, column string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2
	`, table, column).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("check column %s.%s: %w", table, column, err)
	}
	return n > 0, nil
}

func dropColumnIfExists(ctx context.Context, db *sql.DB, table, column string) error {
	has, err := columnExists(ctx, db, table, column)
	if err != nil {
		return err
	}
	if !has {
		return nil
	}
	var stmt string
	switch {
	case table == "events" && column == "icon":
		stmt = `ALTER TABLE events DROP COLUMN icon`
	case table == "raw_events" && column == "icon":
		stmt = `ALTER TABLE raw_events DROP COLUMN icon`
	default:
		return fmt.Errorf("refusing to drop unexpected column %s.%s", table, column)
	}
	if _, err := db.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("drop %s.%s: %w", table, column, err)
	}
	return nil
}

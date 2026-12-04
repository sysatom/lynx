// Package store is the only place for database queries (Ent facades).
package store

import (
	"context"
	"database/sql"
	"fmt"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib" // pgx driver
	"github.com/sysatom/lynx/internal/store/ent/gen"
)

// Store is the Postgres-backed facade over Ent.
type Store struct {
	client *gen.Client
	db     *sql.DB
}

// Open connects to Postgres, runs Ent schema create, and returns a Store.
func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	if err := migrateStoredIconsToSource(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate stored icons: %w", err)
	}
	if err := migrateAPITokenColumns(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate api tokens: %w", err)
	}
	drv := entsql.OpenDB(dialect.Postgres, db)
	client := gen.NewClient(gen.Driver(drv))
	if err := client.Schema.Create(ctx); err != nil {
		_ = client.Close()
		_ = db.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	return &Store{client: client, db: db}, nil
}

// Client exposes the Ent client for advanced queries when needed.
func (s *Store) Client() *gen.Client {
	return s.client
}

// Close closes Ent and the SQL pool.
func (s *Store) Close() error {
	err1 := s.client.Close()
	err2 := s.db.Close()
	if err1 != nil {
		return err1
	}
	return err2
}

// Ping checks database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) withTx(ctx context.Context, fn func(tx *gen.Tx) error) error {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			return fmt.Errorf("%w (rollback: %v)", err, rerr)
		}
		return err
	}
	return tx.Commit()
}

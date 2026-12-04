// Package store is the only place for database queries (Ent facades).
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib" // pgx driver
	"github.com/sysatom/lynx/internal/store/ent/gen"
)

// Pool caps the database/sql connection pool. Zero values use homelab defaults.
type Pool struct {
	MaxOpen     int
	MaxIdle     int
	MaxLifetime time.Duration
}

func (p Pool) apply(db *sql.DB) {
	maxOpen := p.MaxOpen
	if maxOpen <= 0 {
		maxOpen = 25
	}
	maxIdle := p.MaxIdle
	if maxIdle <= 0 {
		maxIdle = 10
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	lifetime := p.MaxLifetime
	if lifetime <= 0 {
		lifetime = 30 * time.Minute
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(lifetime)
}

// Store is the Postgres-backed facade over Ent.
type Store struct {
	client       *gen.Client
	db           *sql.DB
	cleanupBatch int
	cleanupSleep time.Duration
}

// Open connects to Postgres, runs Ent schema create, and returns a Store.
func Open(ctx context.Context, dsn string, pool ...Pool) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	cfg := Pool{}
	if len(pool) > 0 {
		cfg = pool[0]
	}
	cfg.apply(db)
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
	if err := migrateRetentionColumns(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate retention columns: %w", err)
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

// PoolStats returns the current database/sql pool configuration.
func (s *Store) PoolStats() (maxOpen, maxIdle int) {
	return s.db.Stats().MaxOpenConnections, 0
}

// DB exposes the underlying *sql.DB for tests and rare raw queries.
func (s *Store) DB() *sql.DB {
	return s.db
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

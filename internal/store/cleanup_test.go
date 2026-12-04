package store

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
)

func TestDeleteInBatches_RespectsBatchSizeAndStops(t *testing.T) {
	s := &Store{cleanupBatch: 3, cleanupSleep: 0}
	remaining := []string{"a", "b", "c", "d", "e"}
	var deleted []string
	total, err := s.deleteInBatches(context.Background(),
		func(_ context.Context, limit int) ([]string, error) {
			if limit > len(remaining) {
				limit = len(remaining)
			}
			batch := append([]string(nil), remaining[:limit]...)
			return batch, nil
		},
		func(_ context.Context, ids []string) (int, error) {
			deleted = append(deleted, ids...)
			remaining = remaining[len(ids):]
			return len(ids), nil
		},
	)
	require.NoError(t, err)
	require.EqualValues(t, 5, total)
	require.Equal(t, []string{"a", "b", "c", "d", "e"}, deleted)
}

func TestDeleteInBatches_StopsOnCancel(t *testing.T) {
	s := &Store{cleanupBatch: 1, cleanupSleep: 20 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := s.deleteInBatches(ctx,
		func(_ context.Context, _ int) ([]string, error) {
			calls++
			if calls == 1 {
				return []string{"a"}, nil
			}
			cancel()
			return []string{"b"}, nil
		},
		func(_ context.Context, ids []string) (int, error) {
			return len(ids), nil
		},
	)
	require.ErrorIs(t, err, context.Canceled)
	require.GreaterOrEqual(t, calls, 1)
}

func TestPoolApply_UsesHomelabDefaults(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://lynx:lynx@127.0.0.1:1/lynx?sslmode=disable")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	Pool{}.apply(db)
	require.Equal(t, 25, db.Stats().MaxOpenConnections)
}

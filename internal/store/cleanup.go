package store

import (
	"context"
	"time"

	"github.com/sysatom/lynx/internal/store/ent/gen/auditevent"
	"github.com/sysatom/lynx/internal/store/ent/gen/event"
	"github.com/sysatom/lynx/internal/store/ent/gen/ingestidempotency"
	"github.com/sysatom/lynx/internal/store/ent/gen/outboxmessage"
	"github.com/sysatom/lynx/internal/store/ent/gen/pipelinerun"
	"github.com/sysatom/lynx/internal/store/ent/gen/rawevent"
)

const (
	defaultCleanupBatch = 1000
	defaultCleanupSleep = 50 * time.Millisecond
)

// SetCleanup configures batched retention deletes (size and yield sleep).
func (s *Store) SetCleanup(batch int, sleep time.Duration) {
	if batch <= 0 {
		batch = defaultCleanupBatch
	}
	if sleep < 0 {
		sleep = defaultCleanupSleep
	}
	s.cleanupBatch = batch
	s.cleanupSleep = sleep
}

func (s *Store) cleanupParams() (int, time.Duration) {
	batch := s.cleanupBatch
	if batch <= 0 {
		batch = defaultCleanupBatch
	}
	sleep := s.cleanupSleep
	if sleep < 0 {
		sleep = defaultCleanupSleep
	}
	return batch, sleep
}

func (s *Store) deleteInBatches(ctx context.Context, fetchIDs func(ctx context.Context, limit int) ([]string, error), del func(ctx context.Context, ids []string) (int, error)) (int64, error) {
	batch, sleep := s.cleanupParams()
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		ids, err := fetchIDs(ctx, batch)
		if err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		n, err := del(ctx, ids)
		if err != nil {
			return total, err
		}
		total += int64(n)
		if len(ids) < batch {
			return total, nil
		}
		if sleep > 0 {
			timer := time.NewTimer(sleep)
			select {
			case <-ctx.Done():
				timer.Stop()
				return total, ctx.Err()
			case <-timer.C:
			}
		}
	}
}

func (s *Store) DeleteEventsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.deleteInBatches(ctx,
		func(ctx context.Context, limit int) ([]string, error) {
			return s.client.Event.Query().
				Where(event.OccurredAtLT(cutoff)).
				Order(event.ByOccurredAt()).
				Limit(limit).
				IDs(ctx)
		},
		func(ctx context.Context, ids []string) (int, error) {
			return s.client.Event.Delete().Where(event.IDIn(ids...)).Exec(ctx)
		},
	)
}

func (s *Store) DeleteRawEventsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.deleteInBatches(ctx,
		func(ctx context.Context, limit int) ([]string, error) {
			return s.client.RawEvent.Query().
				Where(rawevent.ReceivedAtLT(cutoff)).
				Order(rawevent.ByReceivedAt()).
				Limit(limit).
				IDs(ctx)
		},
		func(ctx context.Context, ids []string) (int, error) {
			return s.client.RawEvent.Delete().Where(rawevent.IDIn(ids...)).Exec(ctx)
		},
	)
}

func (s *Store) DeletePipelineRunsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.deleteInBatches(ctx,
		func(ctx context.Context, limit int) ([]string, error) {
			return s.client.PipelineRun.Query().
				Where(pipelinerun.CreatedAtLT(cutoff)).
				Order(pipelinerun.ByCreatedAt()).
				Limit(limit).
				IDs(ctx)
		},
		func(ctx context.Context, ids []string) (int, error) {
			return s.client.PipelineRun.Delete().Where(pipelinerun.IDIn(ids...)).Exec(ctx)
		},
	)
}

func (s *Store) DeletePublishedOutboxOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.deleteInBatches(ctx,
		func(ctx context.Context, limit int) ([]string, error) {
			return s.client.OutboxMessage.Query().
				Where(
					outboxmessage.PublishedAtNotNil(),
					outboxmessage.PublishedAtLT(cutoff),
				).
				Order(outboxmessage.ByPublishedAt()).
				Limit(limit).
				IDs(ctx)
		},
		func(ctx context.Context, ids []string) (int, error) {
			return s.client.OutboxMessage.Delete().Where(outboxmessage.IDIn(ids...)).Exec(ctx)
		},
	)
}

func (s *Store) DeleteAuditEventsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	return s.deleteInBatches(ctx,
		func(ctx context.Context, limit int) ([]string, error) {
			return s.client.AuditEvent.Query().
				Where(auditevent.AtLT(cutoff)).
				Order(auditevent.ByAt()).
				Limit(limit).
				IDs(ctx)
		},
		func(ctx context.Context, ids []string) (int, error) {
			return s.client.AuditEvent.Delete().Where(auditevent.IDIn(ids...)).Exec(ctx)
		},
	)
}

func (s *Store) DeleteExpiredIdempotency(ctx context.Context, now time.Time) (int64, error) {
	return s.deleteInBatches(ctx,
		func(ctx context.Context, limit int) ([]string, error) {
			return s.client.IngestIdempotency.Query().
				Where(ingestidempotency.ExpiresAtLTE(now)).
				Order(ingestidempotency.ByExpiresAt()).
				Limit(limit).
				IDs(ctx)
		},
		func(ctx context.Context, ids []string) (int, error) {
			return s.client.IngestIdempotency.Delete().Where(ingestidempotency.IDIn(ids...)).Exec(ctx)
		},
	)
}

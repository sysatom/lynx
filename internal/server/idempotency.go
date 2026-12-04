package server

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
)

const maxIdempotencyKeyLen = 256

func ingestIdempotencyHeader(c fiber.Ctx, extras ...string) (string, error) {
	key := strings.TrimSpace(c.Get("Idempotency-Key"))
	if key == "" {
		for _, name := range extras {
			if v := strings.TrimSpace(c.Get(name)); v != "" {
				key = v
				break
			}
		}
	}
	if key == "" {
		return "", nil
	}
	if len(key) > maxIdempotencyKeyLen {
		return "", fiber.NewError(fiber.StatusBadRequest, "idempotency key too long")
	}
	return key, nil
}

func hashIdempotencyKey(key string) string {
	sum := sha256.Sum256([]byte("lynx-idempotency\x00" + key))
	return hex.EncodeToString(sum[:])
}

func (a *App) lookupIngestIdempotency(c fiber.Ctx, principal, key string) ([]event.WriteResult, bool, error) {
	ttl := a.cfg.Ingest.IdempotencyTTLDuration()
	if ttl <= 0 || principal == "" || key == "" {
		return nil, false, nil
	}
	return a.store.LookupIdempotency(c.Context(), principal, hashIdempotencyKey(key), time.Now().UTC())
}

func (a *App) storeIngestIdempotency(c fiber.Ctx, principal, key string, results []event.WriteResult) {
	ttl := a.cfg.Ingest.IdempotencyTTLDuration()
	if ttl <= 0 || principal == "" || key == "" {
		return
	}
	_, err := a.store.PutIdempotency(c.Context(), principal, hashIdempotencyKey(key), results, time.Now().UTC().Add(ttl))
	if err != nil {
		flog.Module("ingest").Warn().Err(err).Str("principal", principal).Msg("failed to record ingest idempotency key")
	}
}

func writeResultCounts(results []event.WriteResult) (created, duplicates int) {
	for _, r := range results {
		if r.Created {
			created++
		} else {
			duplicates++
		}
	}
	return created, duplicates
}

// Package oauth holds shared helpers for connector OAuth providers
// (GitHub, Slack, Trello): idempotency key handling and ingest hooks
// that the HTTP handlers inject from the server App.
package oauth

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/pkg/event"
)

// MaxIdempotencyKeyLen is the maximum accepted Idempotency-Key /
// delivery-id length for OAuth webhook ingest.
const MaxIdempotencyKeyLen = 256

// IngestHooks are server-owned ingest side effects the OAuth webhook
// handlers call after mapping a vendor delivery to a RawEvent.
type IngestHooks struct {
	Lookup       func(c fiber.Ctx, principal, key string) ([]event.WriteResult, bool, error)
	Store        func(c fiber.Ctx, principal, key string, results []event.WriteResult)
	OnWriteError func(c fiber.Ctx, err error) error
	Observe      func(received, created, duplicates int)
}

// IdempotencyHeader returns the Idempotency-Key header, or the first
// non-empty extra header (for example X-GitHub-Delivery).
func IdempotencyHeader(c fiber.Ctx, extras ...string) (string, error) {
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
	if len(key) > MaxIdempotencyKeyLen {
		return "", fiber.NewError(fiber.StatusBadRequest, "idempotency key too long")
	}
	return key, nil
}

// WriteResultCounts splits write results into created vs duplicate counts.
func WriteResultCounts(results []event.WriteResult) (created, duplicates int) {
	for _, r := range results {
		if r.Created {
			created++
		} else {
			duplicates++
		}
	}
	return created, duplicates
}

// Bool01 returns 1 when v is true and 0 otherwise.
func Bool01(v bool) int {
	if v {
		return 1
	}
	return 0
}

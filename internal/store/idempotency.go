package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/ingestidempotency"
	domevent "github.com/sysatom/lynx/pkg/event"
)

// LookupIdempotency returns a stored ingest result when the key is still
// inside its TTL window. A miss is (nil, false, nil).
func (s *Store) LookupIdempotency(ctx context.Context, principal, keyHash string, now time.Time) ([]domevent.WriteResult, bool, error) {
	if principal == "" || keyHash == "" {
		return nil, false, nil
	}
	row, err := s.client.IngestIdempotency.Query().
		Where(
			ingestidempotency.PrincipalEQ(principal),
			ingestidempotency.KeyHashEQ(keyHash),
			ingestidempotency.ExpiresAtGT(now),
		).
		Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return mapsToWriteResults(row.Results), true, nil
}

// PutIdempotency records results for a key. A unique conflict is ignored
// and the existing row is returned instead.
func (s *Store) PutIdempotency(ctx context.Context, principal, keyHash string, results []domevent.WriteResult, expiresAt time.Time) ([]domevent.WriteResult, error) {
	maps := writeResultsToMaps(results)
	err := s.client.IngestIdempotency.Create().
		SetID(uuid.NewString()).
		SetPrincipal(principal).
		SetKeyHash(keyHash).
		SetResults(maps).
		SetExpiresAt(expiresAt).
		OnConflictColumns(ingestidempotency.FieldPrincipal, ingestidempotency.FieldKeyHash).
		Ignore().
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	got, ok, err := s.LookupIdempotency(ctx, principal, keyHash, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if ok {
		return got, nil
	}
	return results, nil
}

// DeleteExpiredIdempotency removes keys whose window has ended.
func (s *Store) DeleteExpiredIdempotency(ctx context.Context, now time.Time) (int64, error) {
	n, err := s.client.IngestIdempotency.Delete().Where(ingestidempotency.ExpiresAtLTE(now)).Exec(ctx)
	return int64(n), err
}

func writeResultsToMaps(results []domevent.WriteResult) []map[string]any {
	out := make([]map[string]any, 0, len(results))
	for _, r := range results {
		out = append(out, map[string]any{"raw_event_id": r.RawEventID, "created": r.Created})
	}
	return out
}

func mapsToWriteResults(rows []map[string]any) []domevent.WriteResult {
	out := make([]domevent.WriteResult, 0, len(rows))
	for _, row := range rows {
		res := domevent.WriteResult{}
		if id, ok := row["raw_event_id"].(string); ok {
			res.RawEventID = id
		}
		if v, ok := row["created"].(bool); ok {
			res.Created = v
		}
		out = append(out, res)
	}
	return out
}

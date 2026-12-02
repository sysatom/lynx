package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/pkg/connector"
)

// LoadConnectorState implements connector.StateStore.
func (s *Store) LoadConnectorState(ctx context.Context, name string) (connector.State, error) {
	row, err := s.client.ConnectorState.Get(ctx, name)
	if err != nil {
		if gen.IsNotFound(err) {
			return connector.State{Name: name}, nil
		}
		return connector.State{}, err
	}
	state := connector.State{
		Name:                row.ID,
		LastError:           row.LastError,
		ConsecutiveFailures: row.ConsecutiveFailures,
		UpdatedAt:           row.UpdatedAt,
	}
	if len(row.Cursor) > 0 {
		state.Cursor = json.RawMessage(row.Cursor)
	}
	if row.LastPollAt != nil {
		state.LastPollAt = *row.LastPollAt
	}
	if row.LastSuccessAt != nil {
		state.LastSuccessAt = *row.LastSuccessAt
	}
	return state, nil
}

// SaveConnectorCursor implements connector.StateStore.
func (s *Store) SaveConnectorCursor(ctx context.Context, name string, cursor json.RawMessage, at time.Time) error {
	create := s.client.ConnectorState.Create().
		SetID(name).
		SetLastPollAt(at).
		SetLastSuccessAt(at).
		SetLastError("").
		SetConsecutiveFailures(0).
		SetUpdatedAt(at)
	if len(cursor) > 0 {
		create.SetCursor([]byte(cursor))
	}
	return create.OnConflictColumns("id").UpdateNewValues().Exec(ctx)
}

// RecordConnectorFailure implements connector.StateStore.
func (s *Store) RecordConnectorFailure(ctx context.Context, name string, errMsg string, at time.Time) error {
	row, err := s.client.ConnectorState.Get(ctx, name)
	if err != nil {
		if gen.IsNotFound(err) {
			return s.client.ConnectorState.Create().
				SetID(name).
				SetLastPollAt(at).
				SetLastError(errMsg).
				SetConsecutiveFailures(1).
				SetUpdatedAt(at).
				Exec(ctx)
		}
		return err
	}
	return s.client.ConnectorState.UpdateOneID(name).
		SetLastPollAt(at).
		SetLastError(errMsg).
		SetConsecutiveFailures(row.ConsecutiveFailures + 1).
		SetUpdatedAt(at).
		Exec(ctx)
}

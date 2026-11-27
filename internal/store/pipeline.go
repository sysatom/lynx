package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/notification"
	entpipeline "github.com/sysatom/lynx/internal/store/ent/gen/pipeline"
	"github.com/sysatom/lynx/pkg/pipeline"
)

// SavePipeline upserts a definition.
func (s *Store) SavePipeline(ctx context.Context, def pipeline.Definition) error {
	return s.client.Pipeline.Create().
		SetID(uuid.NewString()).
		SetName(def.Name).
		SetEnabled(def.Enabled).
		SetDefinition(defMap(def)).
		OnConflictColumns(entpipeline.FieldName).
		Update(func(u *gen.PipelineUpsert) {
			u.SetEnabled(def.Enabled).SetDefinition(defMap(def)).SetUpdatedAt(time.Now().UTC())
		}).
		Exec(ctx)
}

// ListEnabled implements pipeline.DefinitionStore.
func (s *Store) ListEnabled(ctx context.Context) ([]pipeline.Definition, error) {
	rows, err := s.client.Pipeline.Query().Where(entpipeline.EnabledEQ(true)).All(ctx)
	if err != nil {
		return nil, err
	}
	return mapPipelineRows(rows)
}

// ListPipelines returns all pipelines.
func (s *Store) ListPipelines(ctx context.Context) ([]pipeline.Definition, error) {
	rows, err := s.client.Pipeline.Query().Order(entpipeline.ByName()).All(ctx)
	if err != nil {
		return nil, err
	}
	return mapPipelineRows(rows)
}

func mapPipelineRows(rows []*gen.Pipeline) ([]pipeline.Definition, error) {
	out := make([]pipeline.Definition, 0, len(rows))
	for _, r := range rows {
		def, err := defFromMap[pipeline.Definition](r.Definition)
		if err != nil {
			return nil, err
		}
		out = append(out, def)
	}
	return out, nil
}

// GetPipelineByName loads one.
func (s *Store) GetPipelineByName(ctx context.Context, name string) (*pipeline.Definition, error) {
	row, err := s.client.Pipeline.Query().Where(entpipeline.NameEQ(name)).Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	def, err := defFromMap[pipeline.Definition](row.Definition)
	if err != nil {
		return nil, err
	}
	return &def, nil
}

// InsertRun implements pipeline.RunStore.
func (s *Store) InsertRun(ctx context.Context, id, pipelineID, rawEventID, status, errMsg string) error {
	now := time.Now().UTC()
	return s.client.PipelineRun.Create().
		SetID(id).
		SetPipelineID(pipelineID).
		SetRawEventID(rawEventID).
		SetStatus(status).
		SetError(errMsg).
		SetFinishedAt(now).
		OnConflictColumns("id").
		Update(func(u *gen.PipelineRunUpsert) {
			u.SetStatus(status).SetError(errMsg).SetFinishedAt(now)
		}).
		Exec(ctx)
}

// NotifyChannel is a delivery channel row.
type NotifyChannel struct {
	ID      string
	Name    string
	Kind    string
	Config  json.RawMessage
	Enabled bool
}

// SaveNotifyChannel upserts a channel.
func (s *Store) SaveNotifyChannel(ctx context.Context, id, name, kind string, config json.RawMessage, enabled bool) error {
	if id == "" {
		id = uuid.NewString()
	}
	cfg := payloadMap(config)
	return s.client.NotifyChannel.Create().
		SetID(id).
		SetName(name).
		SetKind(kind).
		SetConfig(cfg).
		SetEnabled(enabled).
		OnConflictColumns("name").
		UpdateNewValues().
		Exec(ctx)
}

// ListNotifyChannels lists channels.
func (s *Store) ListNotifyChannels(ctx context.Context) ([]NotifyChannel, error) {
	rows, err := s.client.NotifyChannel.Query().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NotifyChannel, 0, len(rows))
	for _, r := range rows {
		out = append(out, NotifyChannel{
			ID: r.ID, Name: r.Name, Kind: r.Kind, Config: payloadRaw(r.Config), Enabled: r.Enabled,
		})
	}
	return out, nil
}

// Notification is an in-app notice.
type Notification struct {
	ID        string
	Title     string
	Body      string
	Read      bool
	CreatedAt time.Time
}

// InsertNotification stores an in-app notification.
func (s *Store) InsertNotification(ctx context.Context, id, title, body string) error {
	return s.client.Notification.Create().
		SetID(id).
		SetTitle(title).
		SetBody(body).
		Exec(ctx)
}

// ListNotifications returns recent in-app notifications.
func (s *Store) ListNotifications(ctx context.Context, limit int) ([]Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.client.Notification.Query().
		Order(gen.Desc(notification.FieldCreatedAt)).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Notification, 0, len(rows))
	for _, r := range rows {
		out = append(out, Notification{ID: r.ID, Title: r.Title, Body: r.Body, Read: r.Read, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

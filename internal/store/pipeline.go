package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/notification"
	"github.com/sysatom/lynx/internal/store/ent/gen/notifychannel"
	entpipeline "github.com/sysatom/lynx/internal/store/ent/gen/pipeline"
	entpipelinerun "github.com/sysatom/lynx/internal/store/ent/gen/pipelinerun"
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

// DeletePipeline removes a definition by name and reports whether a row existed.
func (s *Store) DeletePipeline(ctx context.Context, name string) (bool, error) {
	n, err := s.client.Pipeline.Delete().Where(entpipeline.NameEQ(name)).Exec(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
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

// GetPipelineRun loads one recorded run by id.
func (s *Store) GetPipelineRun(ctx context.Context, id string) (*PipelineRun, error) {
	row, err := s.client.PipelineRun.Get(ctx, id)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	run := PipelineRun{
		ID: row.ID, PipelineName: row.PipelineID, RawEventID: row.RawEventID,
		Status: pipeline.RunStatus(row.Status), Error: row.Error, CreatedAt: row.CreatedAt, FinishedAt: row.FinishedAt,
	}
	return &run, nil
}

// PipelineRun is one recorded pipeline execution. PipelineName is the
// definition name; the pipeline_id column stores it (runs are inserted with
// the definition name, not the row id).
type PipelineRun struct {
	ID           string
	PipelineName string
	RawEventID   string
	Status       pipeline.RunStatus
	Error        string
	CreatedAt    time.Time
	FinishedAt   *time.Time
}

// PipelineRunSummary aggregates recorded runs.
type PipelineRunSummary struct {
	Total      int
	Successful int
	Failed     int
	Stopped    int
	Suppressed int
	LastRunAt  *time.Time
	LastStatus pipeline.RunStatus
}

// ListPipelineRuns returns recorded runs, newest first. An empty
// pipelineName returns runs for every pipeline. When cursorTime/cursorID
// are set, only runs strictly older than that cursor are returned.
func (s *Store) ListPipelineRuns(ctx context.Context, pipelineName string, status pipeline.RunStatus, cursorTime *time.Time, cursorID string, limit int) ([]PipelineRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := s.client.PipelineRun.Query()
	if pipelineName != "" {
		q = q.Where(entpipelinerun.PipelineIDEQ(pipelineName))
	}
	if status != "" {
		q = q.Where(entpipelinerun.StatusEQ(string(status)))
	}
	if cursorTime != nil && cursorID != "" {
		q = q.Where(entpipelinerun.Or(
			entpipelinerun.CreatedAtLT(*cursorTime),
			entpipelinerun.And(
				entpipelinerun.CreatedAtEQ(*cursorTime),
				entpipelinerun.IDLT(cursorID),
			),
		))
	}
	rows, err := q.
		Order(gen.Desc(entpipelinerun.FieldCreatedAt), gen.Desc(entpipelinerun.FieldID)).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PipelineRun, 0, len(rows))
	for _, r := range rows {
		out = append(out, PipelineRun{
			ID: r.ID, PipelineName: r.PipelineID, RawEventID: r.RawEventID,
			Status: pipeline.RunStatus(r.Status), Error: r.Error, CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt,
		})
	}
	return out, nil
}

// PipelineRunSummaries aggregates recorded runs per pipeline and in total
// using grouped SQL, so the lists page does not load every run row.
func (s *Store) PipelineRunSummaries(ctx context.Context) (map[string]PipelineRunSummary, PipelineRunSummary, error) {
	byPipeline := make(map[string]PipelineRunSummary)
	var total PipelineRunSummary

	rows, err := s.db.QueryContext(ctx, `
		SELECT pipeline_id, status, COUNT(*)
		FROM pipeline_runs
		GROUP BY pipeline_id, status
	`)
	if err != nil {
		return nil, PipelineRunSummary{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, status string
		var n int64
		if err := rows.Scan(&name, &status, &n); err != nil {
			return nil, PipelineRunSummary{}, err
		}
		sum := byPipeline[name]
		addRunCounts(&sum, pipeline.RunStatus(status), n)
		byPipeline[name] = sum
		addRunCounts(&total, pipeline.RunStatus(status), n)
	}
	if err := rows.Err(); err != nil {
		return nil, PipelineRunSummary{}, err
	}

	lasts, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ON (pipeline_id) pipeline_id, status, created_at
		FROM pipeline_runs
		ORDER BY pipeline_id, created_at DESC, id DESC
	`)
	if err != nil {
		return nil, PipelineRunSummary{}, err
	}
	defer lasts.Close()
	var latest *time.Time
	var latestStatus pipeline.RunStatus
	for lasts.Next() {
		var name, status string
		var at time.Time
		if err := lasts.Scan(&name, &status, &at); err != nil {
			return nil, PipelineRunSummary{}, err
		}
		sum := byPipeline[name]
		t := at.UTC()
		sum.LastRunAt = &t
		sum.LastStatus = pipeline.RunStatus(status)
		byPipeline[name] = sum
		if latest == nil || t.After(*latest) {
			tt := t
			latest = &tt
			latestStatus = pipeline.RunStatus(status)
		}
	}
	if err := lasts.Err(); err != nil {
		return nil, PipelineRunSummary{}, err
	}
	if latest != nil {
		total.LastRunAt = latest
		total.LastStatus = latestStatus
	}
	return byPipeline, total, nil
}

func addRunCounts(sum *PipelineRunSummary, status pipeline.RunStatus, n int64) {
	inc := int(n)
	sum.Total += inc
	switch status {
	case pipeline.RunStatusOK:
		sum.Successful += inc
	case pipeline.RunStatusStopped:
		sum.Stopped += inc
	case pipeline.RunStatusSuppressed:
		sum.Suppressed += inc
	default:
		sum.Failed += inc
	}
}

func addRunToSummary(sum *PipelineRunSummary, status pipeline.RunStatus, at time.Time) {
	sum.Total++
	switch status {
	case pipeline.RunStatusOK:
		sum.Successful++
	case pipeline.RunStatusStopped:
		sum.Stopped++
	case pipeline.RunStatusSuppressed:
		sum.Suppressed++
	default:
		sum.Failed++
	}
	// Rows arrive newest first, so the first row seen is the latest run.
	if sum.LastRunAt == nil {
		t := at
		sum.LastRunAt = &t
		sum.LastStatus = status
	}
}

// NotifyChannel is a delivery channel row.
type NotifyChannel struct {
	ID      string
	Name    string
	Kind    string
	Config  json.RawMessage
	Enabled bool
}

// ErrNotifyChannelNameTaken is returned when a create or rename would
// violate the unique channel name constraint.
var ErrNotifyChannelNameTaken = errors.New("a channel with this name already exists")

// SaveNotifyChannel creates a channel, or updates one when id is set.
// A create does not overwrite an existing name; a unique-name collision
// is returned as ErrNotifyChannelNameTaken.
func (s *Store) SaveNotifyChannel(ctx context.Context, id, name, kind string, config json.RawMessage, enabled bool) error {
	cfg := payloadMap(config)
	var err error
	if id != "" {
		err = s.client.NotifyChannel.UpdateOneID(id).
			SetName(name).
			SetKind(kind).
			SetConfig(cfg).
			SetEnabled(enabled).
			Exec(ctx)
	} else {
		err = s.client.NotifyChannel.Create().
			SetID(uuid.NewString()).
			SetName(name).
			SetKind(kind).
			SetConfig(cfg).
			SetEnabled(enabled).
			Exec(ctx)
	}
	if err != nil && gen.IsConstraintError(err) {
		return ErrNotifyChannelNameTaken
	}
	return err
}

// GetNotifyChannelByName loads one channel by unique name.
func (s *Store) GetNotifyChannelByName(ctx context.Context, name string) (*NotifyChannel, error) {
	row, err := s.client.NotifyChannel.Query().Where(notifychannel.NameEQ(name)).Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &NotifyChannel{
		ID: row.ID, Name: row.Name, Kind: row.Kind, Config: payloadRaw(row.Config), Enabled: row.Enabled,
	}, nil
}

// GetNotifyChannel loads one channel by id.
func (s *Store) GetNotifyChannel(ctx context.Context, id string) (*NotifyChannel, error) {
	row, err := s.client.NotifyChannel.Get(ctx, id)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &NotifyChannel{
		ID: row.ID, Name: row.Name, Kind: row.Kind, Config: payloadRaw(row.Config), Enabled: row.Enabled,
	}, nil
}

// DeleteNotifyChannel removes a channel by id and reports whether a row existed.
func (s *Store) DeleteNotifyChannel(ctx context.Context, id string) (bool, error) {
	n, err := s.client.NotifyChannel.Delete().Where(notifychannel.IDEQ(id)).Exec(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListNotifyChannels lists channels.
func (s *Store) ListNotifyChannels(ctx context.Context) ([]NotifyChannel, error) {
	rows, err := s.client.NotifyChannel.Query().Order(notifychannel.ByName()).All(ctx)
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

// MarkNotificationRead sets a notice as read and reports whether a row existed.
func (s *Store) MarkNotificationRead(ctx context.Context, id string) (bool, error) {
	n, err := s.client.Notification.Update().Where(notification.IDEQ(id)).SetRead(true).Save(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// MarkAllNotificationsRead marks every unread in-app notice as read.
func (s *Store) MarkAllNotificationsRead(ctx context.Context) (int, error) {
	return s.client.Notification.Update().Where(notification.ReadEQ(false)).SetRead(true).Save(ctx)
}

// CountUnreadNotifications returns how many in-app notices are unread.
func (s *Store) CountUnreadNotifications(ctx context.Context) (int, error) {
	return s.client.Notification.Query().Where(notification.ReadEQ(false)).Count(ctx)
}

// ClaimTrigger implements pipeline.CooldownStore. It persists the last
// claimed trigger time in Postgres so a restart does not reset the window.
func (s *Store) ClaimTrigger(ctx context.Context, pipelineName, typ, source string, window time.Duration) (bool, time.Time, error) {
	if window <= 0 {
		return true, time.Time{}, nil
	}
	now := time.Now().UTC()
	secs := int(window / time.Second)
	if secs < 1 {
		secs = 1
	}
	const claimSQL = `
INSERT INTO pipeline_cooldowns (id, pipeline_id, event_type, source, last_triggered_at, created_at)
VALUES ($1, $2, $3, $4, $5, $5)
ON CONFLICT (pipeline_id, event_type, source)
DO UPDATE SET last_triggered_at = EXCLUDED.last_triggered_at
WHERE pipeline_cooldowns.last_triggered_at <= EXCLUDED.last_triggered_at - make_interval(secs => $6)
RETURNING last_triggered_at`
	var claimedAt time.Time
	err := s.db.QueryRowContext(ctx, claimSQL, uuid.NewString(), pipelineName, typ, source, now, secs).Scan(&claimedAt)
	if err == nil {
		return true, claimedAt, nil
	}
	if err != sql.ErrNoRows {
		return false, time.Time{}, err
	}
	var last time.Time
	const readSQL = `
SELECT last_triggered_at
FROM pipeline_cooldowns
WHERE pipeline_id = $1 AND event_type = $2 AND source = $3`
	if err := s.db.QueryRowContext(ctx, readSQL, pipelineName, typ, source).Scan(&last); err != nil {
		return false, time.Time{}, err
	}
	return false, last, nil
}

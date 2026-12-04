package store

import (
	"context"
	"time"

	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/notifydelivery"
	"github.com/sysatom/lynx/internal/store/ent/gen/notifyhold"
	"github.com/sysatom/lynx/internal/store/ent/gen/notifysetting"
	"github.com/sysatom/lynx/pkg/notify"
)

// GetNotifySettings loads the singleton delivery rules, or defaults.
func (s *Store) GetNotifySettings(ctx context.Context) (notify.Settings, error) {
	row, err := s.client.NotifySetting.Get(ctx, notify.SettingsID)
	if err != nil {
		if gen.IsNotFound(err) {
			return notify.DefaultSettings(), nil
		}
		return notify.Settings{}, err
	}
	out := notify.Settings{
		QuietEnabled:   row.QuietEnabled,
		QuietStart:     row.QuietStart,
		QuietEnd:       row.QuietEnd,
		Timezone:       row.Timezone,
		StormEnabled:   row.StormEnabled,
		StormWindowSec: row.StormWindowSec,
		StormMax:       row.StormMax,
	}
	out.Normalize()
	return out, nil
}

// SaveNotifySettings upserts the singleton delivery rules.
func (s *Store) SaveNotifySettings(ctx context.Context, settings notify.Settings) error {
	settings.Normalize()
	if err := settings.Validate(); err != nil {
		return err
	}
	return s.client.NotifySetting.Create().
		SetID(notify.SettingsID).
		SetQuietEnabled(settings.QuietEnabled).
		SetQuietStart(settings.QuietStart).
		SetQuietEnd(settings.QuietEnd).
		SetTimezone(settings.Timezone).
		SetStormEnabled(settings.StormEnabled).
		SetStormWindowSec(settings.StormWindowSec).
		SetStormMax(settings.StormMax).
		OnConflictColumns(notifysetting.FieldID).
		Update(func(u *gen.NotifySettingUpsert) {
			u.SetQuietEnabled(settings.QuietEnabled).
				SetQuietStart(settings.QuietStart).
				SetQuietEnd(settings.QuietEnd).
				SetTimezone(settings.Timezone).
				SetStormEnabled(settings.StormEnabled).
				SetStormWindowSec(settings.StormWindowSec).
				SetStormMax(settings.StormMax).
				SetUpdatedAt(time.Now().UTC())
		}).
		Exec(ctx)
}

// InsertNotifyHold stores one deferred delivery.
func (s *Store) InsertNotifyHold(ctx context.Context, id, channelID, title, body, reason, groupKey string) error {
	return s.client.NotifyHold.Create().
		SetID(id).
		SetChannelID(channelID).
		SetTitle(title).
		SetBody(body).
		SetReason(reason).
		SetGroupKey(groupKey).
		Exec(ctx)
}

// ListNotifyHolds returns holds for a reason, optionally created at or before olderThan.
func (s *Store) ListNotifyHolds(ctx context.Context, reason string, olderThan *time.Time) ([]notify.HeldItem, error) {
	q := s.client.NotifyHold.Query().Where(notifyhold.ReasonEQ(reason)).Order(notifyhold.ByCreatedAt())
	if olderThan != nil {
		q = q.Where(notifyhold.CreatedAtLTE(*olderThan))
	}
	rows, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]notify.HeldItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, notify.HeldItem{
			ID: r.ID, ChannelID: r.ChannelID, Title: r.Title, Body: r.Body,
			Reason: r.Reason, GroupKey: r.GroupKey, CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

// DeleteNotifyHolds removes holds by id.
func (s *Store) DeleteNotifyHolds(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.client.NotifyHold.Delete().Where(notifyhold.IDIn(ids...)).Exec(ctx)
	return err
}

// CountNotifyHolds returns how many holds are waiting (all reasons).
func (s *Store) CountNotifyHolds(ctx context.Context) (int, error) {
	return s.client.NotifyHold.Query().Count(ctx)
}

// CountNotifyDeliveries counts immediate sends for storm suppression.
func (s *Store) CountNotifyDeliveries(ctx context.Context, channelID, title string, since time.Time) (int, error) {
	return s.client.NotifyDelivery.Query().
		Where(
			notifydelivery.ChannelIDEQ(channelID),
			notifydelivery.TitleEQ(title),
			notifydelivery.SentAtGTE(since),
		).
		Count(ctx)
}

// InsertNotifyDelivery records one immediate external send.
func (s *Store) InsertNotifyDelivery(ctx context.Context, id, channelID, title string, sentAt time.Time) error {
	return s.client.NotifyDelivery.Create().
		SetID(id).
		SetChannelID(channelID).
		SetTitle(title).
		SetSentAt(sentAt).
		Exec(ctx)
}

// DeleteNotifyDeliveriesBefore removes storm markers older than before.
func (s *Store) DeleteNotifyDeliveriesBefore(ctx context.Context, before time.Time) error {
	_, err := s.client.NotifyDelivery.Delete().Where(notifydelivery.SentAtLT(before)).Exec(ctx)
	return err
}

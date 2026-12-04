package notify

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SettingsStore loads and saves delivery rules.
type SettingsStore interface {
	GetNotifySettings(ctx context.Context) (Settings, error)
}

// HoldStore persists deferred deliveries and recent send markers.
type HoldStore interface {
	InsertNotifyHold(ctx context.Context, id, channelID, title, body, reason, groupKey string) error
	ListNotifyHolds(ctx context.Context, reason string, olderThan *time.Time) ([]HeldItem, error)
	DeleteNotifyHolds(ctx context.Context, ids []string) error
	CountNotifyDeliveries(ctx context.Context, channelID, title string, since time.Time) (int, error)
	InsertNotifyDelivery(ctx context.Context, id, channelID, title string, sentAt time.Time) error
	DeleteNotifyDeliveriesBefore(ctx context.Context, before time.Time) error
}

// WithGovernance attaches durable quiet-hours / storm stores.
// Without them, Notify keeps the legacy immediate-delivery behaviour.
func (s *Service) WithGovernance(settings SettingsStore, holds HoldStore) *Service {
	s.settings = settings
	s.holds = holds
	return s
}

// Flush runs one digest pass: quiet holds when outside quiet hours,
// and storm holds older than the storm window. Digests are delivered
// through deliver (not Notify), so they are not re-held.
func (s *Service) Flush(ctx context.Context, now time.Time) error {
	if s.settings == nil || s.holds == nil {
		return nil
	}
	settings, err := s.settings.GetNotifySettings(ctx)
	if err != nil {
		return err
	}
	settings.Normalize()
	if !settings.InQuietHours(now) {
		if err := s.flushReason(ctx, HoldReasonQuiet, nil); err != nil {
			return err
		}
	}
	older := now.Add(-settings.StormWindow())
	if err := s.flushReason(ctx, HoldReasonStorm, &older); err != nil {
		return err
	}
	return s.holds.DeleteNotifyDeliveriesBefore(ctx, older)
}

func (s *Service) flushReason(ctx context.Context, reason string, olderThan *time.Time) error {
	items, err := s.holds.ListNotifyHolds(ctx, reason, olderThan)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	byChannel := map[string][]HeldItem{}
	for _, it := range items {
		byChannel[it.ChannelID] = append(byChannel[it.ChannelID], it)
	}
	channels, err := s.list(ctx)
	if err != nil {
		return err
	}
	byID := map[string]Channel{}
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	for channelID, held := range byChannel {
		ch, ok := byID[channelID]
		if !ok || !ch.Enabled {
			// Channel gone or disabled: drop holds so they do not pile up.
			ids := make([]string, 0, len(held))
			for _, h := range held {
				ids = append(ids, h.ID)
			}
			if err := s.holds.DeleteNotifyHolds(ctx, ids); err != nil {
				return err
			}
			continue
		}
		title, body := DigestMessage(held)
		if err := s.deliver(ctx, ch, title, body); err != nil {
			return err
		}
		ids := make([]string, 0, len(held))
		for _, h := range held {
			ids = append(ids, h.ID)
		}
		if err := s.holds.DeleteNotifyHolds(ctx, ids); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) maybeHold(ctx context.Context, ch Channel, title, body string, now time.Time) (held bool, err error) {
	if s.settings == nil || s.holds == nil {
		return false, nil
	}
	if ch.Kind == KindInApp {
		return false, nil
	}
	settings, err := s.settings.GetNotifySettings(ctx)
	if err != nil {
		return false, err
	}
	settings.Normalize()
	group := GroupKey(ch.ID, title)
	if settings.InQuietHours(now) {
		return true, s.holds.InsertNotifyHold(ctx, uuid.NewString(), ch.ID, title, body, HoldReasonQuiet, group)
	}
	if !settings.StormEnabled {
		return false, nil
	}
	since := now.Add(-settings.StormWindow())
	n, err := s.holds.CountNotifyDeliveries(ctx, ch.ID, title, since)
	if err != nil {
		return false, err
	}
	if n >= settings.StormMax {
		return true, s.holds.InsertNotifyHold(ctx, uuid.NewString(), ch.ID, title, body, HoldReasonStorm, group)
	}
	return false, nil
}

func (s *Service) recordDelivery(ctx context.Context, ch Channel, title string, now time.Time) error {
	if s.holds == nil || ch.Kind == KindInApp {
		return nil
	}
	return s.holds.InsertNotifyDelivery(ctx, uuid.NewString(), ch.ID, title, now)
}

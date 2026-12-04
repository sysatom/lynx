package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
)

type memGovernance struct {
	mu         sync.Mutex
	settings   Settings
	holds      []HeldItem
	deliveries []struct {
		ChannelID string
		Title     string
		SentAt    time.Time
	}
}

func (m *memGovernance) GetNotifySettings(context.Context) (Settings, error) {
	return m.settings, nil
}

func (m *memGovernance) InsertNotifyHold(_ context.Context, id, channelID, title, body, reason, groupKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.holds = append(m.holds, HeldItem{ID: id, ChannelID: channelID, Title: title, Body: body, Reason: reason, GroupKey: groupKey})
	return nil
}

func (m *memGovernance) ListNotifyHolds(_ context.Context, reason string, olderThan *time.Time) ([]HeldItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]HeldItem, 0)
	for _, h := range m.holds {
		if h.Reason != reason {
			continue
		}
		if olderThan != nil && h.CreatedAt.After(*olderThan) {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}

func (m *memGovernance) DeleteNotifyHolds(_ context.Context, ids []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	keep := m.holds[:0]
	drop := map[string]struct{}{}
	for _, id := range ids {
		drop[id] = struct{}{}
	}
	for _, h := range m.holds {
		if _, ok := drop[h.ID]; !ok {
			keep = append(keep, h)
		}
	}
	m.holds = keep
	return nil
}

func (m *memGovernance) CountNotifyDeliveries(_ context.Context, channelID, title string, since time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, d := range m.deliveries {
		if d.ChannelID == channelID && d.Title == title && !d.SentAt.Before(since) {
			n++
		}
	}
	return n, nil
}

func (m *memGovernance) InsertNotifyDelivery(_ context.Context, _, channelID, title string, sentAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deliveries = append(m.deliveries, struct {
		ChannelID string
		Title     string
		SentAt    time.Time
	}{channelID, title, sentAt})
	return nil
}

func (m *memGovernance) DeleteNotifyDeliveriesBefore(_ context.Context, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	keep := m.deliveries[:0]
	for _, d := range m.deliveries {
		if !d.SentAt.Before(before) {
			keep = append(keep, d)
		}
	}
	m.deliveries = keep
	return nil
}

func TestNotify_QuietHoursHoldsExternal(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		posts++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL})
	require.NoError(t, err)

	gov := &memGovernance{settings: Settings{
		QuietEnabled: true, QuietStart: "00:00", QuietEnd: "23:59", Timezone: "UTC",
		StormEnabled: false, StormWindowSec: 60, StormMax: 1,
	}}
	s := NewService(&fakeInApp{}, func(context.Context) ([]Channel, error) {
		return []Channel{{ID: "wh", Kind: KindWebhook, Config: cfg, Enabled: true}}, nil
	}).WithGovernance(gov, gov)
	s.now = func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) }

	require.NoError(t, s.Notify(context.Background(), "Disk full", "body", "wh"))
	require.Equal(t, 0, posts)
	require.Len(t, gov.holds, 1)
	require.Equal(t, HoldReasonQuiet, gov.holds[0].Reason)
}

func TestNotify_StormHoldsAfterMax(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL})
	require.NoError(t, err)

	gov := &memGovernance{settings: Settings{
		QuietEnabled: false, Timezone: "UTC",
		StormEnabled: true, StormWindowSec: 60, StormMax: 1,
	}}
	s := NewService(&fakeInApp{}, func(context.Context) ([]Channel, error) {
		return []Channel{{ID: "wh", Kind: KindWebhook, Config: cfg, Enabled: true}}, nil
	}).WithGovernance(gov, gov)
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return base }
	s.minGap = 0

	require.NoError(t, s.Notify(context.Background(), "Disk full", "one", "wh"))
	require.Len(t, bodies, 1)
	require.NoError(t, s.Notify(context.Background(), "Disk full", "two", "wh"))
	require.Len(t, bodies, 1)
	require.Len(t, gov.holds, 1)
	require.Equal(t, HoldReasonStorm, gov.holds[0].Reason)
}

func TestNotify_InAppBypassesQuietAndStorm(t *testing.T) {
	inapp := &fakeInApp{}
	gov := &memGovernance{settings: Settings{
		QuietEnabled: true, QuietStart: "00:00", QuietEnd: "23:59", Timezone: "UTC",
		StormEnabled: true, StormWindowSec: 60, StormMax: 1,
	}}
	s := NewService(inapp, func(context.Context) ([]Channel, error) {
		return []Channel{{ID: "inbox", Kind: KindInApp, Enabled: true}}, nil
	}).WithGovernance(gov, gov)
	s.now = func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) }
	require.NoError(t, s.Notify(context.Background(), "Disk full", "body", "inbox"))
	require.Equal(t, 1, inapp.inserted)
	require.Empty(t, gov.holds)
}

func TestFlush_SendsQuietDigest(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL})
	require.NoError(t, err)

	gov := &memGovernance{settings: Settings{
		QuietEnabled: false, Timezone: "UTC", StormEnabled: false, StormWindowSec: 60, StormMax: 1,
	}}
	gov.holds = []HeldItem{
		{ID: "1", ChannelID: "wh", Title: "Disk full", Body: "a", Reason: HoldReasonQuiet, GroupKey: GroupKey("wh", "Disk full")},
		{ID: "2", ChannelID: "wh", Title: "Disk full", Body: "b", Reason: HoldReasonQuiet, GroupKey: GroupKey("wh", "Disk full")},
	}
	s := NewService(&fakeInApp{}, func(context.Context) ([]Channel, error) {
		return []Channel{{ID: "wh", Kind: KindWebhook, Config: cfg, Enabled: true}}, nil
	}).WithGovernance(gov, gov)

	require.NoError(t, s.Flush(context.Background(), time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)))
	require.Len(t, bodies, 1)
	require.JSONEq(t, `{"title":"Lynx digest (2)","body":"2 notifications held:\n- [2] Disk full"}`, bodies[0])
	require.Empty(t, gov.holds)
}

func TestTest_BypassesQuietHours(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		posts++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL})
	require.NoError(t, err)
	gov := &memGovernance{settings: Settings{
		QuietEnabled: true, QuietStart: "00:00", QuietEnd: "23:59", Timezone: "UTC",
	}}
	s := NewService(&fakeInApp{}, func(context.Context) ([]Channel, error) {
		return nil, nil
	}).WithGovernance(gov, gov)
	require.NoError(t, s.Test(context.Background(), Channel{ID: "wh", Kind: KindWebhook, Config: cfg}, TestTitle, TestBody))
	require.Equal(t, 1, posts)
	require.Empty(t, gov.holds)
}

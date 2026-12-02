package miniflux

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector/miniflux/minifluxtest"
)

func loadEntriesFixture(t *testing.T) []minifluxtest.Entry {
	t.Helper()
	raw, err := os.ReadFile("testdata/entries.json")
	require.NoError(t, err)
	var decoded struct {
		Entries []minifluxtest.Entry `json:"entries"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Entries
}

func newTestConnector(t *testing.T, url string, mutate func(*config.MinifluxConfig)) *Connector {
	t.Helper()
	cfg := config.MinifluxConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: url, Interval: "1m"},
		APIKey:          "test-key",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	c, err := New(cfg)
	require.NoError(t, err)
	return c
}

func TestConnector_Poll_BaselineSilentThenNewEntries(t *testing.T) {
	fake := minifluxtest.New("test-key", loadEntriesFixture(t))
	defer fake.Close()
	c := newTestConnector(t, fake.URL(), nil)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.Add(minifluxtest.Entry{ID: 103, Title: "Third post", PublishedAt: "2026-12-01T12:00:00Z"})
	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeEntryCreated, next.Items[0].Type)
	require.Equal(t, "entry:103", next.Items[0].ExternalID)
	require.Equal(t, "Third post", next.Items[0].Title)
	require.JSONEq(t, `{"id":103,"title":"Third post","published_at":"2026-12-01T12:00:00Z"}`, string(next.Items[0].Payload))

	again, err := c.Poll(context.Background(), next.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentEntries(t *testing.T) {
	now := time.Now().UTC()
	fake := minifluxtest.New("test-key", []minifluxtest.Entry{
		{ID: 201, Title: "Old post", PublishedAt: now.Add(-72 * time.Hour).Format(time.RFC3339)},
		{ID: 202, Title: "Recent post", PublishedAt: now.Add(-time.Hour).Format(time.RFC3339)},
	})
	defer fake.Close()
	c := newTestConnector(t, fake.URL(), func(cfg *config.MinifluxConfig) {
		cfg.Backfill = "24h"
	})

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "entry:202", first.Items[0].ExternalID)

	again, err := c.Poll(context.Background(), first.NextCursor)
	require.NoError(t, err)
	require.Empty(t, again.Items)
}

func TestNew_RequiresAPIKey_Behavior(t *testing.T) {
	_, err := New(config.MinifluxConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}

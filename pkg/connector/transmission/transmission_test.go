package transmission

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

// fakeTransmission serves the torrents from testdata/torrents.json and
// lets tests mutate them between polls.
type fakeTransmission struct {
	mu        sync.Mutex
	torrents  []map[string]any
	handshake bool
}

func newFakeTransmission(t *testing.T) *fakeTransmission {
	t.Helper()
	raw, err := os.ReadFile("testdata/torrents.json")
	require.NoError(t, err)
	var decoded struct {
		Arguments struct {
			Torrents []map[string]any `json:"torrents"`
		} `json:"arguments"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return &fakeTransmission{torrents: decoded.Arguments.Torrents}
}

func (f *fakeTransmission) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") != "sess-1" {
			f.mu.Lock()
			f.handshake = true
			f.mu.Unlock()
			w.Header().Set("X-Transmission-Session-Id", "sess-1")
			w.WriteHeader(http.StatusConflict)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"result": "success", "arguments": map[string]any{"torrents": f.torrents}})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func (f *fakeTransmission) completeFirst() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents[0]["percentDone"] = 1.0
	f.torrents[0]["doneDate"] = 1764586800
	f.torrents[0]["status"] = 6
}

func (f *fakeTransmission) addTorrent(torrent map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents = append(f.torrents, torrent)
}

func TestConnector_Poll_CompletionTransitionAfterBaseline(t *testing.T) {
	fake := newFakeTransmission(t)
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.TransmissionConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"}})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")
	require.True(t, fake.handshake, "client performed the 409 session handshake")

	steady, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Empty(t, steady.Items, "unchanged state emits nothing")

	fake.completeFirst()
	fake.addTorrent(map[string]any{
		"hashString": "def456", "name": "debian.iso", "status": 4,
		"dateCreated": 1764590400, "doneDate": 0, "percentDone": 0.1, "totalSize": 2000,
	})
	// A torrent first seen already complete yields added only: no
	// completion edge was ever observed for it.
	fake.addTorrent(map[string]any{
		"hashString": "ghi789", "name": "arch.iso", "status": 6,
		"dateCreated": 1764590400, "doneDate": 1764594000, "percentDone": 1.0, "totalSize": 3000,
	})
	next, err := c.Poll(context.Background(), steady.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 3)
	byExternalID := map[string]string{}
	for _, item := range next.Items {
		byExternalID[item.ExternalID] = item.Type
	}
	require.Equal(t, TypeTorrentCompleted, byExternalID["torrent:abc123:completed"])
	require.Equal(t, TypeTorrentAdded, byExternalID["torrent:def456:added"])
	require.Equal(t, TypeTorrentAdded, byExternalID["torrent:ghi789:added"])
	require.NotContains(t, byExternalID, "torrent:ghi789:completed")
}

func TestConnector_Transitions_BackfillEmitsRecentAddedOnly(t *testing.T) {
	now := time.Unix(1764594000, 0).UTC()
	c := &Connector{backfill: 24 * time.Hour}
	cur := cursor{Torrents: map[string]torrentState{}}
	items := c.transitions(&cur, []torrent{
		{Hash: "old", Name: "old.iso", DateCreated: now.Add(-72 * time.Hour).Unix()},
		{Hash: "new", Name: "new.iso", DateCreated: now.Add(-time.Hour).Unix(), DoneDate: now.Add(-30 * time.Minute).Unix(), PercentDone: 1},
	}, now)
	require.Len(t, items, 1, "backfill replays recent additions, not completions never observed in transition")
	require.Equal(t, "torrent:new:added", items[0].ExternalID)
	require.True(t, cur.Initialized)
}

func TestDecodeTorrents_ParsesFixtureTorrent(t *testing.T) {
	raw, err := os.ReadFile("testdata/torrents.json")
	require.NoError(t, err)
	torrents, err := decodeTorrents(raw)
	require.NoError(t, err)
	require.Len(t, torrents, 1)
	require.Equal(t, "abc123", torrents[0].Hash)
	require.False(t, isCompleted(torrents[0]))
}

func TestNew_RequiresEndpoint_Behavior(t *testing.T) {
	_, err := New(config.TransmissionConfig{})
	require.Error(t, err)
}

func TestConnector_Poll_RemovedAfterBaseline(t *testing.T) {
	// testdata/torrents.json is a torrent-get envelope with the fields this
	// connector requests (hashString, name, status, dateCreated, doneDate,
	// percentDone, totalSize). After the torrent disappears from that list,
	// the removal event keeps the last known hash and name.
	fake := newFakeTransmission(t)
	require.Equal(t, "abc123", fake.torrents[0]["hashString"])
	require.Equal(t, "ubuntu.iso", fake.torrents[0]["name"])
	require.Equal(t, 4, int(fake.torrents[0]["status"].(float64)))
	require.Contains(t, fake.torrents[0], "totalSize")
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.TransmissionConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"}})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items)

	fake.mu.Lock()
	fake.torrents = []map[string]any{}
	fake.mu.Unlock()
	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeTorrentRemoved, next.Items[0].Type)
	require.Equal(t, "torrent:abc123:removed", next.Items[0].ExternalID)
	require.Equal(t, "Removed: ubuntu.iso", next.Items[0].Title)
	var payload map[string]any
	require.NoError(t, sonic.Unmarshal(next.Items[0].Payload, &payload))
	require.Equal(t, "abc123", payload["hashString"])
	require.Equal(t, "ubuntu.iso", payload["name"])
	require.NotContains(t, payload, "session")
	require.NotContains(t, string(next.Items[0].Payload), "session")
}

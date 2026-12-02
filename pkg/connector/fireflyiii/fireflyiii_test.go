package fireflyiii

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

type fakeFirefly struct {
	mu   sync.Mutex
	data []map[string]any
}

func (f *fakeFirefly) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{
			"data": f.data,
			"meta": map[string]any{"pagination": map[string]any{"total_pages": 1, "current_page": 1}},
		})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}

func loadFixture(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/transactions.json")
	require.NoError(t, err)
	var decoded struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, sonic.Unmarshal(raw, &decoded))
	return decoded.Data
}

func TestConnector_Poll_BaselineSilentThenNewTransaction(t *testing.T) {
	fake := &fakeFirefly{data: loadFixture(t)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.FireflyIIIConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	baseline, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, baseline.Items, "first poll only establishes the baseline")

	fake.mu.Lock()
	fake.data = append(fake.data, map[string]any{
		"type": "transactions", "id": "53",
		"attributes": map[string]any{
			"created_at":   "2026-12-01T12:00:00Z",
			"transactions": []map[string]any{{"description": "Coffee", "date": "2026-12-01T12:00:00Z", "type": "withdrawal", "amount": "5"}},
		},
	})
	fake.mu.Unlock()

	next, err := c.Poll(context.Background(), baseline.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.Equal(t, TypeTransactionCreated, next.Items[0].Type)
	require.Equal(t, "transaction:53", next.Items[0].ExternalID)
	require.Equal(t, "Coffee", next.Items[0].Title)
}

func TestConnector_Poll_BackfillEmitsOnlyRecentTransactions(t *testing.T) {
	now := time.Now().UTC()
	tx := func(id string, description string, at time.Time) map[string]any {
		return map[string]any{
			"type": "transactions", "id": id,
			"attributes": map[string]any{
				"created_at":   at.Format(time.RFC3339),
				"transactions": []map[string]any{{"description": description, "date": at.Format(time.RFC3339), "type": "withdrawal", "amount": "1"}},
			},
		}
	}
	fake := &fakeFirefly{data: []map[string]any{
		tx("52", "Recent transaction", now.Add(-time.Hour)),
		tx("51", "Old transaction", now.Add(-72*time.Hour)),
	}}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	c, err := New(config.FireflyIIIConfig{
		ConnectorConfig: config.ConnectorConfig{Endpoint: srv.URL, Interval: "1m", Backfill: "24h"},
		Token:           "test-token",
	})
	require.NoError(t, err)

	first, err := c.Poll(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, first.Items, 1, "backfill emits only records inside the window")
	require.Equal(t, "transaction:52", first.Items[0].ExternalID)
}

func TestNew_RequiresToken_Behavior(t *testing.T) {
	_, err := New(config.FireflyIIIConfig{ConnectorConfig: config.ConnectorConfig{Endpoint: "http://example"}})
	require.Error(t, err)
}

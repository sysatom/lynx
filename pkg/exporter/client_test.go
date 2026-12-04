package exporter

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

func TestIngest_PostsItemsWithAuthAndParsesResults_Behavior(t *testing.T) {
	var gotAuth, gotContentType string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"raw_event_id":"re-1","created":true}]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "secret-token")
	results, err := c.Ingest(context.Background(), event.IngestItem{
		Source: "test", ExternalID: "ext-1", Type: "demo.ping",
	})
	require.NoError(t, err)
	require.Equal(t, "Bearer secret-token", gotAuth)
	require.Equal(t, "application/json", gotContentType)
	var sent ingestRequest
	require.NoError(t, sonic.Unmarshal(gotBody, &sent))
	require.Len(t, sent.Events, 1)
	require.Equal(t, "ext-1", sent.Events[0].ExternalID)
	require.Len(t, results, 1)
	require.Equal(t, "re-1", results[0].RawEventID)
	require.True(t, results[0].Created)
}

func TestIngest_ErrorStatusIncludesBody_Behavior(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad token"}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL, "bad").Ingest(context.Background(), event.IngestItem{Source: "s", ExternalID: "e", Type: "t"})
	require.ErrorContains(t, err, "ingest status 401")
	require.ErrorContains(t, err, "bad token")
}

func TestHeartbeat_PostsSourceWithAuth_Behavior(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	require.NoError(t, NewClient(srv.URL, "secret-token").Heartbeat(context.Background(), "docker"))
	require.Equal(t, "/api/v1/ingest/heartbeat", gotPath)
	require.Equal(t, "Bearer secret-token", gotAuth)
	var sent heartbeatRequest
	require.NoError(t, sonic.Unmarshal(gotBody, &sent))
	require.Equal(t, "docker", sent.Source)
}

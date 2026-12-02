package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
)

type fakeInApp struct{ inserted int }

func (f *fakeInApp) InsertNotification(_ context.Context, _, _, _ string) error {
	f.inserted++
	return nil
}

func serviceWith(ch Channel) *Service {
	return NewService(&fakeInApp{}, func(context.Context) ([]Channel, error) {
		return []Channel{ch}, nil
	})
}

func TestNotify_WebhookPostsJSON_Behavior(t *testing.T) {
	var gotContentType string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL})
	require.NoError(t, err)
	s := serviceWith(Channel{ID: "wh", Kind: KindWebhook, Config: cfg, Enabled: true})
	require.NoError(t, s.Notify(context.Background(), "Title", "Body", "wh"))
	require.Equal(t, "application/json", gotContentType)
	require.JSONEq(t, `{"title":"Title","body":"Body"}`, string(gotBody))
}

func TestNotify_NtfyPostsBodyWithTitleHeader_Behavior(t *testing.T) {
	var gotTitle, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTitle = r.Header.Get("Title")
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL, "topic": "alerts"})
	require.NoError(t, err)
	s := serviceWith(Channel{ID: "nt", Kind: KindNtfy, Config: cfg, Enabled: true})
	require.NoError(t, s.Notify(context.Background(), "Heads up", "something happened", "nt"))
	require.Equal(t, "Heads up", gotTitle)
	require.Equal(t, "/alerts", gotPath)
	require.Equal(t, "something happened", gotBody)
}

func TestNotify_ErrorStatusFails_Behavior(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	cfg, err := sonic.Marshal(map[string]string{"url": srv.URL})
	require.NoError(t, err)
	s := serviceWith(Channel{ID: "wh", Kind: KindWebhook, Config: cfg, Enabled: true})
	require.ErrorContains(t, s.Notify(context.Background(), "t", "b", "wh"), "webhook status 502")
}

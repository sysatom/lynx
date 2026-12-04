package pipeline

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

func TestIsTransientStepError(t *testing.T) {
	require.False(t, IsTransientStepError(nil))
	require.False(t, IsTransientStepError(context.Canceled))
	require.False(t, IsTransientStepError(&StatusError{Status: 401, Msg: "step n: status 401"}))
	require.False(t, IsTransientStepError(&StatusError{Status: 403, Msg: "status 403"}))
	require.False(t, IsTransientStepError(&StatusError{Status: 404, Msg: "status 404"}))
	require.False(t, IsTransientStepError(errors.New("channel not found")))
	require.False(t, IsTransientStepError(errors.New("channel disabled")))
	require.True(t, IsTransientStepError(&StatusError{Status: 429, Msg: "status 429"}))
	require.True(t, IsTransientStepError(&StatusError{Status: 503, Msg: "step x: status 503"}))
	require.True(t, IsTransientStepError(errors.New("webhook status 502")))
	require.True(t, IsTransientStepError(fmt.Errorf("step h: %w", &net.DNSError{Err: "i/o timeout", IsTimeout: true})))
	require.True(t, IsTransientStepError(errors.New("dial tcp 127.0.0.1:9: connect: connection refused")))
	require.True(t, IsTransientStepError(context.DeadlineExceeded))
}

func TestResolveRetry_DefaultsAndOverride(t *testing.T) {
	got := ResolveRetry(RetryConfig{Enabled: true}, nil)
	require.True(t, got.Enabled)
	require.Equal(t, DefaultRetryAttempts, got.Attempts)
	require.Equal(t, DefaultRetryInterval, got.Interval)

	off := false
	got = ResolveRetry(RetryConfig{Enabled: true, Attempts: 3, Interval: time.Second}, &RetryOverride{Enabled: &off, Attempts: 5})
	require.False(t, got.Enabled)
	require.Equal(t, 5, got.Attempts)
}

func TestRunner_RetriesTransientHTTPThenSucceeds(t *testing.T) {
	hits := 0
	srv := newRetryHTTPServer(t, func() int {
		hits++
		if hits < 3 {
			return 503
		}
		return 200
	})
	def := Definition{
		Name:    "p",
		Enabled: true,
		Steps: []Step{{
			Name:   "call",
			Action: ActionHTTPRequest,
			Config: []byte(`{"url":"` + srv + `","method":"POST"}`),
		}},
	}
	runs := &captureRuns{}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, nil, nil, runs, 2*time.Second).
		WithRetry(RetryConfig{Enabled: true, Attempts: 3, Interval: 10 * time.Millisecond})
	out, err := runner.HandleRawEvent(context.Background(), event.RawEvent{ID: "re1", Type: "demo.ping"})
	require.NoError(t, err)
	require.Empty(t, out.Failed)
	require.Equal(t, 3, hits)
	require.Equal(t, string(RunStatusOK), runs.status)
}

func TestRunner_DoesNotRetryClientErrors(t *testing.T) {
	hits := 0
	srv := newRetryHTTPServer(t, func() int {
		hits++
		return 404
	})
	def := Definition{
		Name:    "p",
		Enabled: true,
		Steps: []Step{{
			Name:   "call",
			Action: ActionHTTPRequest,
			Config: []byte(`{"url":"` + srv + `","method":"POST"}`),
		}},
	}
	runs := &captureRuns{}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, nil, nil, runs, 2*time.Second).
		WithRetry(RetryConfig{Enabled: true, Attempts: 3, Interval: 10 * time.Millisecond})
	out, err := runner.HandleRawEvent(context.Background(), event.RawEvent{ID: "re1", Type: "demo.ping"})
	require.NoError(t, err)
	require.Len(t, out.Failed, 1)
	require.Equal(t, 1, hits)
	require.Equal(t, string(RunStatusFailed), runs.status)
}

func newRetryHTTPServer(t *testing.T, status func() int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status())
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

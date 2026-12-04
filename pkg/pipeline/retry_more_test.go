package pipeline

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

func TestRetryConfig_NormalizeClampsAttemptsAndInterval(t *testing.T) {
	got := RetryConfig{Attempts: 0, Interval: 0}.Normalize()
	require.Equal(t, DefaultRetryAttempts, got.Attempts)
	require.Equal(t, DefaultRetryInterval, got.Interval)

	got = RetryConfig{Attempts: 99, Interval: time.Nanosecond}.Normalize()
	require.Equal(t, MaxRetryAttempts, got.Attempts)
	require.Equal(t, 200*time.Millisecond, got.Interval)

	got = RetryConfig{Attempts: 2, Interval: time.Hour}.Normalize()
	require.Equal(t, 2, got.Attempts)
	require.Equal(t, 15*time.Second, got.Interval)
}

func TestHTTPStatusOfAndStatusError(t *testing.T) {
	require.Equal(t, 0, HTTPStatusOf(nil))
	require.Equal(t, 0, HTTPStatusOf(errors.New("no status here")))
	require.Equal(t, 502, HTTPStatusOf(errors.New("webhook status 502")))
	require.Equal(t, 503, HTTPStatusOf(&StatusError{Status: 503}))
	require.Empty(t, (*StatusError)(nil).Error())
	require.Equal(t, "status 429", (&StatusError{Status: 429}).Error())
	require.Equal(t, "boom", (&StatusError{Status: 500, Msg: "boom"}).Error())
}

func TestIsTransientStepError_MoreCases(t *testing.T) {
	require.True(t, IsTransientStepError(io.EOF))
	require.True(t, IsTransientStepError(errors.New("read: connection reset by peer")))
	require.True(t, IsTransientStepError(errors.New("no such host")))
	require.True(t, IsTransientStepError(errors.New("tls handshake timeout")))
	require.False(t, IsTransientStepError(errors.New("unknown action \"flop\"")))
	require.False(t, IsTransientStepError(errors.New("url is private")))
	require.False(t, IsTransientStepError(errors.New("template: no such field")))
}

func TestRunner_DoesNotRetryWhenDisabled(t *testing.T) {
	hits := 0
	srv := newRetryHTTPServer(t, func() int {
		hits++
		return 503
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
		WithRetry(RetryConfig{Enabled: false, Attempts: 3, Interval: 10 * time.Millisecond})
	out, err := runner.HandleRawEvent(context.Background(), event.RawEvent{ID: "re1", Type: "demo.ping"})
	require.NoError(t, err)
	require.Len(t, out.Failed, 1)
	require.Equal(t, 1, hits)
}

func TestRunner_ExhaustsTransientRetriesThenFails(t *testing.T) {
	hits := 0
	srv := newRetryHTTPServer(t, func() int {
		hits++
		return 503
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
	require.Equal(t, 3, hits)
	require.Equal(t, string(RunStatusFailed), runs.status)
}

func TestRunner_StopsRetryingWhenLaterAttemptIsPermanent(t *testing.T) {
	hits := 0
	srv := newRetryHTTPServer(t, func() int {
		hits++
		if hits == 1 {
			return 503
		}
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
	require.Equal(t, 2, hits)
}

func TestRunner_RetriesTransientNotifyThenSucceeds(t *testing.T) {
	n := &flakyNotifier{failUntil: 2, err: &StatusError{Status: 503, Msg: "webhook status 503"}}
	def := Definition{
		Name:    "p",
		Enabled: true,
		Steps: []Step{{
			Name:   "n",
			Action: ActionNotify,
			Config: []byte(`{"title":"t","body":"b","channel":"hook"}`),
		}},
	}
	runs := &captureRuns{}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, n, nil, runs, 2*time.Second).
		WithRetry(RetryConfig{Enabled: true, Attempts: 3, Interval: 10 * time.Millisecond})
	out, err := runner.HandleRawEvent(context.Background(), event.RawEvent{ID: "re1", Type: "demo.ping"})
	require.NoError(t, err)
	require.Empty(t, out.Failed)
	require.Equal(t, 3, n.hits)
	require.Equal(t, string(RunStatusOK), runs.status)
}

func TestRunner_CancelsRetryWaitOnContextDone(t *testing.T) {
	hits := 0
	srv := newRetryHTTPServer(t, func() int {
		hits++
		return 429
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
	ctx, cancel := context.WithCancel(context.Background())
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, nil, nil, &captureRuns{}, 2*time.Second).
		WithRetry(RetryConfig{Enabled: true, Attempts: 3, Interval: time.Second})
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	out, err := runner.HandleRawEvent(ctx, event.RawEvent{ID: "re1", Type: "demo.ping"})
	require.NoError(t, err)
	require.Len(t, out.Failed, 1)
	require.Equal(t, 1, hits)
}

type flakyNotifier struct {
	hits      int
	failUntil int
	err       error
}

func (f *flakyNotifier) Notify(context.Context, string, string, string) error {
	f.hits++
	if f.hits <= f.failUntil {
		return f.err
	}
	return nil
}

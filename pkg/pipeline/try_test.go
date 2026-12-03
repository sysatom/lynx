package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/action"
	"github.com/sysatom/lynx/pkg/event"
)

func testRawEvent() event.RawEvent {
	return event.RawEvent{
		ID: "re-try", Source: "docker", Type: "docker.health", Title: "Disk full",
		Payload: []byte(`{"free": 0, "status": "down"}`),
	}
}

func TestTrySteps_DryRunDoesNotNotifyOrRecord(t *testing.T) {
	notifyCfg, err := sonic.Marshal(NotifyConfig{Title: "{{ .title }}", Body: "free={{ .payload.free }}", Channel: "inbox"})
	require.NoError(t, err)
	notifier := &captureNotifier{}
	runs := &captureRuns{}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, runs, time.Second)
	steps := []Step{{Name: "notify-me", Action: ActionNotify, Config: notifyCfg}}

	out, err := runner.TrySteps(context.Background(), steps, testRawEvent(), TryOptions{Mode: TryModeThrough})
	require.NoError(t, err)
	require.Equal(t, RunStatusOK, out.Status)
	require.False(t, out.Delivered)
	require.Empty(t, notifier.title)
	require.Empty(t, runs.id)
	require.Len(t, out.Steps, 1)
	require.Equal(t, "ran", out.Steps[0].Status)
	require.Equal(t, "Disk full", out.Steps[0].Detail["title"])
	require.Equal(t, "free=0", out.Steps[0].Detail["body"])
	require.Equal(t, "inbox", out.Steps[0].Detail["channel"])
	require.Equal(t, false, out.Steps[0].Detail["sent"])
}

func TestTrySteps_LiveDeliverySendsNotify(t *testing.T) {
	notifyCfg, err := sonic.Marshal(NotifyConfig{Title: "{{ .title }}", Body: "sent"})
	require.NoError(t, err)
	notifier := &captureNotifier{}
	runs := &captureRuns{}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, runs, time.Second)
	steps := []Step{{Name: "notify-me", Action: ActionNotify, Config: notifyCfg}}

	out, err := runner.TrySteps(context.Background(), steps, testRawEvent(), TryOptions{Mode: TryModeThrough, Deliver: true})
	require.NoError(t, err)
	require.Equal(t, RunStatusOK, out.Status)
	require.True(t, out.Delivered)
	require.Equal(t, "Disk full", notifier.title)
	require.Equal(t, "sent", notifier.body)
	require.Empty(t, runs.id)
	require.Equal(t, true, out.Steps[0].Detail["sent"])
}

func TestTrySteps_HTTPPolicyAppliesInDryRun(t *testing.T) {
	httpCfg, err := sonic.Marshal(HTTPRequestConfig{URL: "http://127.0.0.1/hooks", Method: "POST", Body: "x={{ .payload.free }}"})
	require.NoError(t, err)
	policy, err := action.NewHTTPPolicy(nil, nil)
	require.NoError(t, err)
	runner := NewRunner(fakeDefinitionStore{}, &captureNotifier{}, policy, &captureRuns{}, time.Second)
	steps := []Step{{Name: "hook", Action: ActionHTTPRequest, Config: httpCfg}}

	out, err := runner.TrySteps(context.Background(), steps, testRawEvent(), TryOptions{})
	require.NoError(t, err)
	require.Equal(t, RunStatusFailed, out.Status)
	require.Contains(t, out.Error, "blocked address")
	require.Equal(t, "failed", out.Steps[0].Status)
	require.Equal(t, "http://127.0.0.1/hooks", out.Steps[0].Detail["url"])
	require.Equal(t, "x=0", out.Steps[0].Detail["body"])
	require.Equal(t, true, out.Steps[0].Detail["blocked"])
	require.Equal(t, false, out.Steps[0].Detail["sent"])
}

func TestTrySteps_ThroughAndOnly(t *testing.T) {
	setCfg, err := sonic.Marshal(SetConfig{Name: "free", Value: "{{ .payload.free }}"})
	require.NoError(t, err)
	condCfg, err := sonic.Marshal(ConditionConfig{When: `{{ eq .vars.free "0" }}`, OnFalse: OnFalseStop})
	require.NoError(t, err)
	notifyCfg, err := sonic.Marshal(NotifyConfig{Title: "free={{ .vars.free }}", Body: "go"})
	require.NoError(t, err)
	steps := []Step{
		{Name: "set-free", Action: ActionSet, Config: setCfg},
		{Name: "if-empty", Action: ActionCondition, Config: condCfg},
		{Name: "notify-me", Action: ActionNotify, Config: notifyCfg},
	}
	notifier := &captureNotifier{}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, &captureRuns{}, time.Second)

	through, err := runner.TrySteps(context.Background(), steps, testRawEvent(), TryOptions{Mode: TryModeThrough, StepIndex: 2})
	require.NoError(t, err)
	require.Equal(t, RunStatusOK, through.Status)
	require.Len(t, through.Steps, 3)
	require.Equal(t, "0", through.Vars["free"])
	require.Equal(t, true, through.Steps[1].Detail["matched"])
	require.Equal(t, "free=0", through.Steps[2].Detail["title"])
	require.Empty(t, notifier.title)

	only, err := runner.TrySteps(context.Background(), steps, testRawEvent(), TryOptions{Mode: TryModeOnly, StepIndex: 2, Deliver: true})
	require.NoError(t, err)
	require.Equal(t, RunStatusOK, only.Status)
	require.Equal(t, "setup", only.Steps[0].Status)
	require.Equal(t, "setup", only.Steps[1].Status)
	require.Equal(t, "ran", only.Steps[2].Status)
	require.Equal(t, "free=0", notifier.title)
	require.Equal(t, true, only.Steps[2].Detail["sent"])
}

func TestTrySteps_RejectsInvalidDefinition(t *testing.T) {
	runner := NewRunner(fakeDefinitionStore{}, &captureNotifier{}, nil, nil, time.Second)
	_, err := runner.TrySteps(context.Background(), []Step{{
		Name: "c", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{}),
	}}, testRawEvent(), TryOptions{})
	require.Error(t, err)
	var stepErr *StepError
	require.ErrorAs(t, err, &stepErr)
	require.Equal(t, 0, stepErr.Index)
	require.Equal(t, "c", stepErr.Name)
}

func TestNormalizeTryMode(t *testing.T) {
	require.Equal(t, TryModeOnly, NormalizeTryMode("only"))
	require.Equal(t, TryModeThrough, NormalizeTryMode(""))
	require.Equal(t, TryModeThrough, NormalizeTryMode("all"))
}

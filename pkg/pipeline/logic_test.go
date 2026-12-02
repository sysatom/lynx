package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

type listNotifier struct {
	titles []string
}

func (c *listNotifier) Notify(_ context.Context, title, _, _ string) error {
	c.titles = append(c.titles, title)
	return nil
}

func rawEvent(id, typ, title, payload string) event.RawEvent {
	re := event.RawEvent{ID: id, Source: "docker", Type: typ, Title: title}
	if payload != "" {
		re.Payload = []byte(payload)
	}
	return re
}

func runDef(t *testing.T, def Definition, re event.RawEvent, notify Notifier, runs RunStore) HandleResult {
	t.Helper()
	if notify == nil {
		notify = &listNotifier{}
	}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, notify, nil, runs, time.Second)
	result, err := runner.HandleRawEvent(context.Background(), re)
	require.NoError(t, err)
	return result
}

func TestRunner_SetVarRendersInLaterNotify(t *testing.T) {
	def := Definition{
		Name:    "set-then-notify",
		Enabled: true,
		Trigger: Trigger{Type: "docker.health"},
		Steps: []Step{
			{Name: "remember", Action: ActionSet, Config: mustConfig(t, SetConfig{
				Name: "free", Value: "{{ .payload.free }}",
			})},
			{Name: "notify-me", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{
				Title: "{{ .vars.free }} of {{ .title }}",
				Body:  "ok",
			})},
		},
	}
	require.NoError(t, ValidateSteps(def.Steps))
	notifier := &listNotifier{}
	runs := &captureRuns{}
	result := runDef(t, def, rawEvent("re1", "docker.health", "Disk", `{"free":"12G"}`), notifier, runs)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"12G of Disk"}, notifier.titles)
	require.Equal(t, string(RunStatusOK), runs.status)
	require.Empty(t, runs.errMsg)
}

func TestRunner_SetVarDoesNotLeakAcrossPipelines(t *testing.T) {
	first := Definition{
		Name: "writer", Enabled: true, Trigger: Trigger{Type: "demo.ping"},
		Steps: []Step{{Name: "s", Action: ActionSet, Config: mustConfig(t, SetConfig{Name: "secret", Value: "leaked"})}},
	}
	second := Definition{
		Name: "reader", Enabled: true, Trigger: Trigger{Type: "demo.ping"},
		Steps: []Step{{Name: "n", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{
			Title: "{{ .vars.secret }}", Body: "x",
		})}},
	}
	notifier := &listNotifier{}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{first, second}}, notifier, nil, nil, time.Second)
	result, err := runner.HandleRawEvent(context.Background(), rawEvent("re1", "demo.ping", "hi", `{}`))
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"<no value>"}, notifier.titles)
}

func TestRunner_ConditionFalseStopsWithoutLaterSteps(t *testing.T) {
	def := Definition{
		Name: "guard", Enabled: true, Trigger: Trigger{Type: "docker.health"},
		Steps: []Step{
			{Name: "only-down", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When:   `{{ eq .payload.status "down" }}`,
				Reason: "status is {{ .payload.status }}",
			})},
			{Name: "notify-me", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "should-not-run", Body: "x"})},
		},
	}
	require.NoError(t, ValidateSteps(def.Steps))
	notifier := &listNotifier{}
	runs := &captureRuns{}
	result := runDef(t, def, rawEvent("re1", "docker.health", "Disk", `{"status":"up"}`), notifier, runs)
	require.Empty(t, result.Failed)
	require.Empty(t, notifier.titles)
	require.Equal(t, string(RunStatusStopped), runs.status)
	require.Equal(t, "step only-down: status is up", runs.errMsg)
}

func TestRunner_ConditionTrueContinues(t *testing.T) {
	def := Definition{
		Name: "guard", Enabled: true, Trigger: Trigger{Type: "docker.health"},
		Steps: []Step{
			{Name: "only-down", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When: `{{ eq .payload.status "down" }}`,
			})},
			{Name: "notify-me", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "alert", Body: "x"})},
		},
	}
	notifier := &listNotifier{}
	runs := &captureRuns{}
	result := runDef(t, def, rawEvent("re1", "docker.health", "Disk", `{"status":"down"}`), notifier, runs)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"alert"}, notifier.titles)
	require.Equal(t, string(RunStatusOK), runs.status)
}

func TestRunner_ConditionFalseFailsWhenConfigured(t *testing.T) {
	def := Definition{
		Name: "assert", Enabled: true, Trigger: Trigger{Type: "docker.health"},
		Steps: []Step{
			{Name: "must-down", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When:    `{{ eq .payload.status "down" }}`,
				OnFalse: OnFalseFail,
				Reason:  "expected down",
			})},
			{Name: "notify-me", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "alert", Body: "x"})},
		},
	}
	notifier := &listNotifier{}
	runs := &captureRuns{}
	result := runDef(t, def, rawEvent("re1", "docker.health", "Disk", `{"status":"up"}`), notifier, runs)
	require.Len(t, result.Failed, 1)
	require.ErrorContains(t, result.Failed[0].Err, "step must-down: expected down")
	require.Empty(t, notifier.titles)
	require.Equal(t, string(RunStatusFailed), runs.status)
}

func TestRunner_ConditionUnrecognizedResultFails(t *testing.T) {
	def := Definition{
		Name: "bad-when", Enabled: true, Trigger: Trigger{Type: "docker.health"},
		Steps: []Step{
			{Name: "check", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When: "{{ .payload.status }}",
			})},
			{Name: "notify-me", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "alert", Body: "x"})},
		},
	}
	notifier := &listNotifier{}
	runs := &captureRuns{}
	result := runDef(t, def, rawEvent("re1", "docker.health", "Disk", `{"status":"down"}`), notifier, runs)
	require.Len(t, result.Failed, 1)
	require.ErrorContains(t, result.Failed[0].Err, `condition result "down" is not a boolean`)
	require.Empty(t, notifier.titles)
	require.Equal(t, string(RunStatusFailed), runs.status)
}

func TestRunner_ConditionSkipNextAndGoto(t *testing.T) {
	t.Run("skip_next", func(t *testing.T) {
		def := Definition{
			Name: "skip", Enabled: true, Trigger: Trigger{Type: "demo.ping"},
			Steps: []Step{
				{Name: "maybe", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
					When: "false", OnFalse: OnFalseSkipNext,
				})},
				{Name: "skipped", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "a", Body: "x"})},
				{Name: "kept", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "b", Body: "x"})},
			},
		}
		require.NoError(t, ValidateSteps(def.Steps))
		notifier := &listNotifier{}
		runs := &captureRuns{}
		result := runDef(t, def, rawEvent("re1", "demo.ping", "hi", `{}`), notifier, runs)
		require.Empty(t, result.Failed)
		require.Equal(t, []string{"b"}, notifier.titles)
		require.Equal(t, string(RunStatusOK), runs.status)
	})
	t.Run("goto else branch", func(t *testing.T) {
		def := Definition{
			Name: "branch", Enabled: true, Trigger: Trigger{Type: "demo.ping"},
			Steps: []Step{
				{Name: "maybe", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
					When: "false", OnFalse: OnFalseGoto, Goto: "else",
				})},
				{Name: "then", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "then", Body: "x"})},
				{Name: "halt", Action: ActionStop, Config: mustConfig(t, StopConfig{Reason: "then done"})},
				{Name: "else", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "else", Body: "x"})},
			},
		}
		require.NoError(t, ValidateSteps(def.Steps))
		notifier := &listNotifier{}
		runs := &captureRuns{}
		result := runDef(t, def, rawEvent("re1", "demo.ping", "hi", `{}`), notifier, runs)
		require.Empty(t, result.Failed)
		require.Equal(t, []string{"else"}, notifier.titles)
		require.Equal(t, string(RunStatusOK), runs.status)
	})
	t.Run("goto not taken when true", func(t *testing.T) {
		def := Definition{
			Name: "branch", Enabled: true, Trigger: Trigger{Type: "demo.ping"},
			Steps: []Step{
				{Name: "maybe", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
					When: "true", OnFalse: OnFalseGoto, Goto: "else",
				})},
				{Name: "then", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "then", Body: "x"})},
				{Name: "halt", Action: ActionStop, Config: mustConfig(t, StopConfig{Reason: "then done"})},
				{Name: "else", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "else", Body: "x"})},
			},
		}
		notifier := &listNotifier{}
		runs := &captureRuns{}
		result := runDef(t, def, rawEvent("re1", "demo.ping", "hi", `{}`), notifier, runs)
		require.Empty(t, result.Failed)
		require.Equal(t, []string{"then"}, notifier.titles)
		require.Equal(t, string(RunStatusStopped), runs.status)
		require.Equal(t, "step halt: then done", runs.errMsg)
	})
}

func TestRunner_StopEndsRunWithoutFailure(t *testing.T) {
	def := Definition{
		Name: "early-exit", Enabled: true, Trigger: Trigger{Type: "demo.ping"},
		Steps: []Step{
			{Name: "first", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "first", Body: "x"})},
			{Name: "halt", Action: ActionStop, Config: mustConfig(t, StopConfig{Reason: "enough"})},
			{Name: "later", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "later", Body: "x"})},
		},
	}
	require.NoError(t, ValidateSteps(def.Steps))
	notifier := &listNotifier{}
	runs := &captureRuns{}
	result := runDef(t, def, rawEvent("re1", "demo.ping", "hi", `{}`), notifier, runs)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"first"}, notifier.titles)
	require.Equal(t, string(RunStatusStopped), runs.status)
	require.Equal(t, "step halt: enough", runs.errMsg)
}

func TestParseConditionBool(t *testing.T) {
	cases := []struct {
		in      string
		want    bool
		wantErr bool
	}{
		{"true", true, false},
		{" YES ", true, false},
		{"1", true, false},
		{"false", false, false},
		{"0", false, false},
		{"", false, false},
		{"down", false, true},
		{"<no value>", false, true},
	}
	for _, tc := range cases {
		got, err := parseConditionBool(tc.in)
		if tc.wantErr {
			require.Error(t, err, tc.in)
			continue
		}
		require.NoError(t, err, tc.in)
		require.Equal(t, tc.want, got, tc.in)
	}
}

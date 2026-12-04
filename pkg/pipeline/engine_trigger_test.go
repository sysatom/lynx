package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

type recordingNotifier struct {
	titles []string
}

func (c *recordingNotifier) Notify(_ context.Context, title, _, _ string) error {
	c.titles = append(c.titles, title)
	return nil
}

type recordingRuns struct {
	pipelines []string
}

func (c *recordingRuns) InsertRun(_ context.Context, _, pipelineID, _, _, _ string) error {
	c.pipelines = append(c.pipelines, pipelineID)
	return nil
}

func notifyStep(t *testing.T, title string) []Step {
	t.Helper()
	cfg, err := sonic.Marshal(NotifyConfig{Title: title, Body: "ok"})
	require.NoError(t, err)
	return []Step{{Name: "n", Action: ActionNotify, Config: cfg}}
}

func TestRunner_HandleRawEvent_RunsAllMatchingEnabled(t *testing.T) {
	notifier := &recordingNotifier{}
	runs := &recordingRuns{}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{
		{Name: "one", Enabled: true, Trigger: Trigger{Type: "demo.ping"}, Steps: notifyStep(t, "one")},
		{Name: "two", Enabled: true, Trigger: Trigger{Type: "demo.ping"}, Steps: notifyStep(t, "two")},
		{Name: "other-type", Enabled: true, Trigger: Trigger{Type: "demo.other"}, Steps: notifyStep(t, "other")},
	}}, notifier, nil, runs, time.Second)

	result, err := runner.HandleRawEvent(context.Background(), event.RawEvent{ID: "re1", Type: "demo.ping", Title: "hi"})
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"one", "two"}, notifier.titles)
	require.Equal(t, []string{"one", "two"}, runs.pipelines)
}

func TestRunner_TriggerDefinition_RunsOnlyTheNamedPipeline(t *testing.T) {
	notifier := &recordingNotifier{}
	runs := &recordingRuns{}
	one := Definition{Name: "one", Enabled: true, Trigger: Trigger{Type: "demo.ping"}, Steps: notifyStep(t, "one")}
	two := Definition{Name: "two", Enabled: true, Trigger: Trigger{Type: "demo.ping"}, Steps: notifyStep(t, "two")}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{one, two}}, notifier, nil, runs, time.Second)

	result, err := runner.TriggerDefinition(context.Background(), two, event.RawEvent{ID: "re1", Type: "demo.ping", Title: "hi"})
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"two"}, notifier.titles)
	require.Equal(t, []string{"two"}, runs.pipelines)
}

func TestRunner_TriggerDefinition_RejectsDisabledAndMismatched(t *testing.T) {
	notifier := &recordingNotifier{}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, nil, time.Second)
	def := Definition{Name: "one", Enabled: false, Trigger: Trigger{Type: "demo.ping"}, Steps: notifyStep(t, "one")}

	_, err := runner.TriggerDefinition(context.Background(), def, event.RawEvent{ID: "re1", Type: "demo.ping"})
	require.ErrorIs(t, err, ErrPipelineNotEnabled)
	require.Empty(t, notifier.titles)

	def.Enabled = true
	_, err = runner.TriggerDefinition(context.Background(), def, event.RawEvent{ID: "re1", Type: "demo.other"})
	require.ErrorIs(t, err, ErrPipelineTriggerMismatch)
	require.Empty(t, notifier.titles)
}

func TestRunner_HandleRawEvent_MatchesSeverityAndType(t *testing.T) {
	notifier := &recordingNotifier{}
	runs := &recordingRuns{}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{
		{Name: "errors", Enabled: true, Trigger: Trigger{Type: "docker.container.died", Severity: "error"}, Steps: notifyStep(t, "errors")},
		{Name: "warnings", Enabled: true, Trigger: Trigger{Type: "docker.container.died", Severity: "warning"}, Steps: notifyStep(t, "warnings")},
		{Name: "any-sev", Enabled: true, Trigger: Trigger{Type: "docker.container.died"}, Steps: notifyStep(t, "any-sev")},
		{Name: "any-type-error", Enabled: true, Trigger: Trigger{Severity: "error"}, Steps: notifyStep(t, "any-type-error")},
	}}, notifier, nil, runs, time.Second)

	result, err := runner.HandleRawEvent(context.Background(), event.RawEvent{ID: "re1", Type: "docker.container.died", Title: "died"})
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"warnings", "any-sev"}, notifier.titles)
	require.Equal(t, []string{"warnings", "any-sev"}, runs.pipelines)
}

func TestRunner_TriggerDefinition_RejectsSeverityMismatch(t *testing.T) {
	notifier := &recordingNotifier{}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, nil, time.Second)
	def := Definition{Name: "one", Enabled: true, Trigger: Trigger{Type: "docker.container.died", Severity: "error"}, Steps: notifyStep(t, "one")}

	_, err := runner.TriggerDefinition(context.Background(), def, event.RawEvent{ID: "re1", Type: "docker.container.died"})
	require.ErrorIs(t, err, ErrPipelineTriggerMismatch)
	require.Empty(t, notifier.titles)

	def.Trigger.Severity = "warning"
	result, err := runner.TriggerDefinition(context.Background(), def, event.RawEvent{ID: "re1", Type: "docker.container.died"})
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, []string{"one"}, notifier.titles)
}

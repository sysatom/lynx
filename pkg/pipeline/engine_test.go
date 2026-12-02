package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

type fakeDefinitionStore struct {
	defs []Definition
}

func (f fakeDefinitionStore) ListEnabled(context.Context) ([]Definition, error) {
	return f.defs, nil
}

type captureNotifier struct {
	title   string
	body    string
	channel string
}

func (c *captureNotifier) Notify(_ context.Context, title, body, channelID string) error {
	c.title = title
	c.body = body
	c.channel = channelID
	return nil
}

func TestRunner_PresetVariablesRenderInNotifyStep(t *testing.T) {
	notifyCfg, err := sonic.Marshal(NotifyConfig{
		Title: "{{ .title }}|{{ .type }}|{{ .source }}",
		Body: "{{ .raw_event.ID }}|{{ .raw_event.ExternalID }}|{{ .raw_event.Icon }}|" +
			"{{ .raw_event.OccurredAt }}|{{ .payload.message }}|{{ .payload.nested.count }}",
	})
	require.NoError(t, err)

	notifier := &captureNotifier{}
	runner := NewRunner(
		fakeDefinitionStore{defs: []Definition{{
			Name:    "preset-vars",
			Enabled: true,
			Trigger: Trigger{Type: "docker.health"},
			Steps:   []Step{{Name: "notify-me", Action: ActionNotify, Config: notifyCfg}},
		}}},
		notifier, nil, nil, time.Second,
	)

	occurred := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	result, err := runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re1", Source: "docker", ExternalID: "ext-9", Type: "docker.health",
		Title: "Disk full", Icon: "disk",
		Payload:    []byte(`{"message":"hello","nested":{"count":2}}`),
		OccurredAt: occurred,
	})
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, "Disk full|docker.health|docker", notifier.title)
	require.Equal(t,
		"re1|ext-9|disk|2026-12-02 03:04:05 +0000 UTC|hello|2",
		notifier.body,
	)
}

type captureRuns struct {
	id, pipelineID, rawEventID, status, errMsg string
}

func (c *captureRuns) InsertRun(_ context.Context, id, pipelineID, rawEventID, status, errMsg string) error {
	c.id, c.pipelineID, c.rawEventID, c.status, c.errMsg = id, pipelineID, rawEventID, status, errMsg
	return nil
}

func TestRunner_RunDefinition_RunsDisabledWithoutTriggerMatch(t *testing.T) {
	notifyCfg, err := sonic.Marshal(NotifyConfig{Title: "{{ .title }}", Body: "retry"})
	require.NoError(t, err)
	notifier := &captureNotifier{}
	runs := &captureRuns{}
	def := Definition{
		Name:    "disk-full",
		Enabled: false,
		Trigger: Trigger{Type: "docker.health"},
		Steps:   []Step{{Name: "n", Action: ActionNotify, Config: notifyCfg}},
	}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, runs, time.Second)
	err = runner.RunDefinition(context.Background(), def, event.RawEvent{
		ID: "re-9", Type: "demo.ping", Title: "hi",
	})
	require.NoError(t, err)
	require.Equal(t, "hi", notifier.title)
	require.Equal(t, "retry", notifier.body)
	require.Equal(t, "re-9:disk-full", runs.id)
	require.Equal(t, "disk-full", runs.pipelineID)
	require.Equal(t, "re-9", runs.rawEventID)
	require.Equal(t, string(RunStatusOK), runs.status)
}

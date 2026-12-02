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

package pipeline

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

// memoryCooldown is an in-process CooldownStore for tests.
type memoryCooldown struct {
	mu   sync.Mutex
	last map[string]time.Time
	now  func() time.Time
}

func newMemoryCooldown() *memoryCooldown {
	return &memoryCooldown{
		last: map[string]time.Time{},
		now:  func() time.Time { return time.Now() },
	}
}

func cooldownKey(pipeline, typ, source string) string {
	return pipeline + "\x00" + typ + "\x00" + source
}

func (m *memoryCooldown) ClaimTrigger(_ context.Context, pipeline, typ, source string, window time.Duration) (bool, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := cooldownKey(pipeline, typ, source)
	now := m.now()
	if last, ok := m.last[key]; ok && now.Sub(last) < window {
		return false, last, nil
	}
	m.last[key] = now
	return true, now, nil
}

type multiRuns struct {
	mu   sync.Mutex
	rows []capturedRun
}

type capturedRun struct {
	id, pipelineID, rawEventID, status, errMsg string
}

func (c *multiRuns) InsertRun(_ context.Context, id, pipelineID, rawEventID, status, errMsg string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rows = append(c.rows, capturedRun{id, pipelineID, rawEventID, status, errMsg})
	return nil
}

func cooldownNotifyStep(t *testing.T) Step {
	t.Helper()
	cfg, err := sonic.Marshal(NotifyConfig{Title: "{{ .title }}", Body: "ok"})
	require.NoError(t, err)
	return Step{Name: "n", Action: ActionNotify, Config: cfg}
}

func TestRunner_HandleRawEvent_SuppressesCooldownMatches(t *testing.T) {
	notifier := &captureNotifier{}
	runs := &multiRuns{}
	cool := newMemoryCooldown()
	start := time.Date(2026, 12, 4, 7, 0, 0, 0, time.UTC)
	cool.now = func() time.Time { return start }
	def := Definition{
		Name:    "disk-full",
		Enabled: true,
		Trigger: Trigger{Type: "docker.health", CooldownEnabled: true, CooldownSeconds: 60},
		Steps:   []Step{cooldownNotifyStep(t)},
	}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, notifier, nil, runs, time.Second).WithCooldown(cool)

	first, err := runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re-1", Type: "docker.health", Source: "docker", Title: "down",
	})
	require.NoError(t, err)
	require.Empty(t, first.Failed)
	require.Equal(t, "down", notifier.title)
	require.Len(t, runs.rows, 1)
	require.Equal(t, string(RunStatusOK), runs.rows[0].status)

	cool.now = func() time.Time { return start.Add(30 * time.Second) }
	notifier.title = ""
	second, err := runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re-2", Type: "docker.health", Source: "docker", Title: "down again",
	})
	require.NoError(t, err)
	require.Empty(t, second.Failed)
	require.Empty(t, notifier.title)
	require.Len(t, runs.rows, 2)
	require.Equal(t, string(RunStatusSuppressed), runs.rows[1].status)
	require.Contains(t, runs.rows[1].errMsg, "cooldown:")
	require.NotContains(t, runs.rows[1].errMsg, "stopped")

	// A different source is a different cooldown key and still runs.
	third, err := runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re-3", Type: "docker.health", Source: "other", Title: "other host",
	})
	require.NoError(t, err)
	require.Empty(t, third.Failed)
	require.Equal(t, "other host", notifier.title)
	require.Equal(t, string(RunStatusOK), runs.rows[2].status)

	// After the window, the original source may run again.
	cool.now = func() time.Time { return start.Add(60 * time.Second) }
	fourth, err := runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re-4", Type: "docker.health", Source: "docker", Title: "later",
	})
	require.NoError(t, err)
	require.Empty(t, fourth.Failed)
	require.Equal(t, "later", notifier.title)
	require.Equal(t, string(RunStatusOK), runs.rows[3].status)
}

func TestRunner_RunDefinition_IgnoresCooldown(t *testing.T) {
	notifier := &captureNotifier{}
	runs := &multiRuns{}
	cool := newMemoryCooldown()
	def := Definition{
		Name:    "disk-full",
		Enabled: true,
		Trigger: Trigger{Type: "docker.health", CooldownEnabled: true, CooldownSeconds: 60},
		Steps:   []Step{cooldownNotifyStep(t)},
	}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, notifier, nil, runs, time.Second).WithCooldown(cool)
	re := event.RawEvent{ID: "re-1", Type: "docker.health", Source: "docker", Title: "one"}
	_, err := runner.HandleRawEvent(context.Background(), re)
	require.NoError(t, err)
	err = runner.RunDefinition(context.Background(), def, event.RawEvent{
		ID: "re-retry", Type: "docker.health", Source: "docker", Title: "retry",
	})
	require.NoError(t, err)
	require.Equal(t, "retry", notifier.title)
	require.Equal(t, string(RunStatusOK), runs.rows[1].status)
}

func TestRunner_TriggerDefinition_RespectsCooldown(t *testing.T) {
	notifier := &captureNotifier{}
	runs := &multiRuns{}
	cool := newMemoryCooldown()
	def := Definition{
		Name:    "disk-full",
		Enabled: true,
		Trigger: Trigger{Type: "docker.health", CooldownEnabled: true, CooldownSeconds: 60},
		Steps:   []Step{cooldownNotifyStep(t)},
	}
	runner := NewRunner(fakeDefinitionStore{}, notifier, nil, runs, time.Second).WithCooldown(cool)
	re := event.RawEvent{ID: "re-1", Type: "docker.health", Source: "docker", Title: "one"}
	_, err := runner.TriggerDefinition(context.Background(), def, re)
	require.NoError(t, err)
	out, err := runner.TriggerDefinition(context.Background(), def, event.RawEvent{
		ID: "re-2", Type: "docker.health", Source: "docker", Title: "two",
	})
	require.NoError(t, err)
	require.Empty(t, out.Failed)
	require.Equal(t, "one", notifier.title)
	require.Equal(t, string(RunStatusSuppressed), runs.rows[1].status)
}

func TestRunner_HandleRawEvent_NoStoreMeansNoCooldown(t *testing.T) {
	notifier := &captureNotifier{}
	def := Definition{
		Name:    "disk-full",
		Enabled: true,
		Trigger: Trigger{Type: "docker.health", CooldownEnabled: true, CooldownSeconds: 60},
		Steps:   []Step{cooldownNotifyStep(t)},
	}
	runner := NewRunner(fakeDefinitionStore{defs: []Definition{def}}, notifier, nil, nil, time.Second)
	_, err := runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re-1", Type: "docker.health", Source: "docker", Title: "one",
	})
	require.NoError(t, err)
	_, err = runner.HandleRawEvent(context.Background(), event.RawEvent{
		ID: "re-2", Type: "docker.health", Source: "docker", Title: "two",
	})
	require.NoError(t, err)
	require.Equal(t, "two", notifier.title)
}

package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/event"
)

func TestTrigger_Matches_EmptySeverityKeepsTypeOnlyBehavior(t *testing.T) {
	typeOnly := Trigger{Type: "demo.ping"}
	require.True(t, typeOnly.Matches("demo.ping", event.SeverityInfo))
	require.True(t, typeOnly.Matches("demo.ping", event.SeverityCritical))
	require.False(t, typeOnly.Matches("demo.other", event.SeverityInfo))

	open := Trigger{}
	require.True(t, open.Matches("demo.ping", event.SeverityInfo))
	require.True(t, open.Matches("anything", event.SeverityCritical))
}

func TestTrigger_Matches_SeverityAndType(t *testing.T) {
	both := Trigger{Type: "docker.container.died", Severity: "warning"}
	require.True(t, both.Matches("docker.container.died", event.SeverityWarning))
	require.False(t, both.Matches("docker.container.died", event.SeverityError))
	require.False(t, both.Matches("demo.ping", event.SeverityWarning))

	sevOnly := Trigger{Severity: "error"}
	require.True(t, sevOnly.Matches("demo.ping", event.SeverityError))
	require.False(t, sevOnly.Matches("demo.ping", event.SeverityInfo))
}

func TestValidateTrigger(t *testing.T) {
	require.NoError(t, ValidateTrigger(Trigger{}))
	require.NoError(t, ValidateTrigger(Trigger{Type: "demo.ping"}))
	require.NoError(t, ValidateTrigger(Trigger{Severity: "error"}))
	require.NoError(t, ValidateTrigger(Trigger{Severity: " CRITICAL "}))
	err := ValidateTrigger(Trigger{Severity: "fatal"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "fatal")
}

func TestTrigger_Normalize(t *testing.T) {
	tr := Trigger{Type: "  demo.ping  ", Severity: " Warning "}
	tr.Normalize()
	require.Equal(t, "demo.ping", tr.Type)
	require.Equal(t, "warning", tr.Severity)
}

func TestValidateTrigger_Cooldown(t *testing.T) {
	require.NoError(t, ValidateTrigger(Trigger{}))
	require.NoError(t, ValidateTrigger(Trigger{CooldownSeconds: 60}))
	require.NoError(t, ValidateTrigger(Trigger{CooldownEnabled: true, CooldownSeconds: 60}))
	require.Error(t, ValidateTrigger(Trigger{CooldownEnabled: true}))
	require.Error(t, ValidateTrigger(Trigger{CooldownEnabled: true, CooldownSeconds: 0}))
	require.Error(t, ValidateTrigger(Trigger{CooldownSeconds: -1}))
	require.Error(t, ValidateTrigger(Trigger{CooldownSeconds: MaxCooldownSeconds + 1}))
	tr := Trigger{CooldownEnabled: true, CooldownSeconds: 30}
	require.Equal(t, 30*time.Second, tr.CooldownWindow())
	require.Zero(t, Trigger{CooldownSeconds: 30}.CooldownWindow())
}

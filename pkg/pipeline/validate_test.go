package pipeline

import (
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/require"
)

func mustConfig(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := sonic.Marshal(v)
	require.NoError(t, err)
	return raw
}

func TestValidateSteps_RejectsUnknownAction(t *testing.T) {
	err := ValidateSteps([]Step{{
		Name: "bad", Action: "webhook", Config: mustConfig(t, map[string]any{}),
	}})
	require.Error(t, err)
	require.Contains(t, err.Error(), `unknown action "webhook"`)
}

func TestValidateSteps_AcceptsClosedSet(t *testing.T) {
	err := ValidateSteps([]Step{
		{Name: "n", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{Title: "{{ .title }}", Body: "b"})},
		{Name: "h", Action: ActionHTTPRequest, Config: mustConfig(t, HTTPRequestConfig{URL: "http://127.0.0.1/x"})},
		{Name: "s", Action: ActionSet, Config: mustConfig(t, SetConfig{Name: "free", Value: "{{ .payload.free }}"})},
		{Name: "c", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{When: `{{ eq .payload.status "down" }}`})},
		{Name: "x", Action: ActionStop, Config: mustConfig(t, StopConfig{Reason: "done"})},
	})
	require.NoError(t, err)
}

func TestValidateSteps_SetAndConditionRules(t *testing.T) {
	t.Run("set reserved name", func(t *testing.T) {
		err := ValidateSteps([]Step{{
			Name: "s", Action: ActionSet, Config: mustConfig(t, SetConfig{Name: "payload", Value: "x"}),
		}})
		require.Error(t, err)
		require.Contains(t, err.Error(), "reserved")
	})
	t.Run("set invalid name", func(t *testing.T) {
		err := ValidateSteps([]Step{{
			Name: "s", Action: ActionSet, Config: mustConfig(t, SetConfig{Name: "foo-bar", Value: "x"}),
		}})
		require.Error(t, err)
		require.Contains(t, err.Error(), "must match")
	})
	t.Run("condition missing when", func(t *testing.T) {
		err := ValidateSteps([]Step{{
			Name: "c", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{}),
		}})
		require.Error(t, err)
		require.Contains(t, err.Error(), "when is required")
	})
	t.Run("condition unknown on_false", func(t *testing.T) {
		err := ValidateSteps([]Step{{
			Name: "c", Action: ActionCondition,
			Config: mustConfig(t, ConditionConfig{When: "true", OnFalse: "continue"}),
		}})
		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown on_false")
	})
	t.Run("goto missing target", func(t *testing.T) {
		err := ValidateSteps([]Step{
			{Name: "c", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When: "true", OnFalse: OnFalseGoto, Goto: "later",
			})},
			{Name: "n", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{})},
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a later step")
	})
	t.Run("goto backward rejected", func(t *testing.T) {
		err := ValidateSteps([]Step{
			{Name: "early", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{})},
			{Name: "c", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When: "false", OnFalse: OnFalseGoto, Goto: "early",
			})},
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a later step")
	})
	t.Run("goto later unique target", func(t *testing.T) {
		err := ValidateSteps([]Step{
			{Name: "c", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{
				When: `{{ eq .type "x" }}`, OnFalse: OnFalseGoto, Goto: "else",
			})},
			{Name: "then", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{})},
			{Name: "else", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{})},
		})
		require.NoError(t, err)
	})
	t.Run("goto with unused field when not goto", func(t *testing.T) {
		err := ValidateSteps([]Step{{
			Name: "c", Action: ActionCondition,
			Config: mustConfig(t, ConditionConfig{When: "true", OnFalse: OnFalseStop, Goto: "x"}),
		}})
		require.Error(t, err)
		require.Contains(t, err.Error(), "only valid when on_false is goto")
	})
}

func TestValidateSteps_StepErrorPointsAtIndex(t *testing.T) {
	err := ValidateSteps([]Step{
		{Name: "ok", Action: ActionNotify, Config: mustConfig(t, NotifyConfig{})},
		{Name: "if-down", Action: ActionCondition, Config: mustConfig(t, ConditionConfig{})},
	})
	require.Error(t, err)
	var stepErr *StepError
	require.ErrorAs(t, err, &stepErr)
	require.Equal(t, 1, stepErr.Index)
	require.Equal(t, "if-down", stepErr.Name)
	require.Contains(t, stepErr.Error(), "when is required")
}

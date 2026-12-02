package pipeline

import (
	"fmt"
	"strings"
)

func varsFrom(data map[string]any) map[string]any {
	if existing, ok := data["vars"].(map[string]any); ok && existing != nil {
		return existing
	}
	vars := map[string]any{}
	data["vars"] = vars
	return vars
}

func runSet(step Step, data map[string]any) error {
	var cfg SetConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	if err := ValidateVarName(cfg.Name); err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	value, err := render(cfg.Value, data)
	if err != nil {
		return fmt.Errorf("step %s value: %w", step.Name, err)
	}
	varsFrom(data)[cfg.Name] = value
	return nil
}

func runStop(step Step, data map[string]any) (string, error) {
	var cfg StopConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return "", fmt.Errorf("step %s: %w", step.Name, err)
	}
	reason, err := render(cfg.Reason, data)
	if err != nil {
		return "", fmt.Errorf("step %s reason: %w", step.Name, err)
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Sprintf("step %s: stopped", step.Name), nil
	}
	return fmt.Sprintf("step %s: %s", step.Name, reason), nil
}

// runCondition returns the index of the next step to execute. A non-empty
// stopReason ends the run as stopped. An error fails the run.
func runCondition(step Step, data map[string]any, steps []Step, index int) (next int, stopReason string, err error) {
	var cfg ConditionConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return 0, "", fmt.Errorf("step %s: %w", step.Name, err)
	}
	if cfg.When == "" {
		return 0, "", fmt.Errorf("step %s: condition when is required", step.Name)
	}
	rendered, err := render(cfg.When, data)
	if err != nil {
		return 0, "", fmt.Errorf("step %s when: %w", step.Name, err)
	}
	matched, err := parseConditionBool(rendered)
	if err != nil {
		return 0, "", fmt.Errorf("step %s: %w", step.Name, err)
	}
	if matched {
		return index + 1, "", nil
	}
	reason, err := render(cfg.Reason, data)
	if err != nil {
		return 0, "", fmt.Errorf("step %s reason: %w", step.Name, err)
	}
	return applyOnFalse(step, steps, index, cfg, strings.TrimSpace(reason))
}

func applyOnFalse(step Step, steps []Step, index int, cfg ConditionConfig, reason string) (int, string, error) {
	onFalse := cfg.OnFalse
	if onFalse == "" {
		onFalse = OnFalseStop
	}
	if reason == "" {
		reason = "condition was false"
	}
	switch onFalse {
	case OnFalseStop:
		return 0, fmt.Sprintf("step %s: %s", step.Name, reason), nil
	case OnFalseFail:
		return 0, "", fmt.Errorf("step %s: %s", step.Name, reason)
	case OnFalseSkipNext:
		return index + 2, "", nil
	case OnFalseGoto:
		target, err := gotoIndex(steps, index, cfg.Goto)
		if err != nil {
			return 0, "", fmt.Errorf("step %s: %w", step.Name, err)
		}
		return target, "", nil
	default:
		return 0, "", fmt.Errorf("step %s: unknown on_false %q", step.Name, cfg.OnFalse)
	}
}

func parseConditionBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "t", "yes", "y", "1":
		return true, nil
	case "false", "f", "no", "n", "0", "":
		return false, nil
	default:
		return false, fmt.Errorf("condition result %q is not a boolean", raw)
	}
}

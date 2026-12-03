package pipeline

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/bytedance/sonic"
)

var varNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// reservedTemplateKeys cannot be used as set variable names because they
// already exist in the step template data.
var reservedTemplateKeys = map[string]struct{}{
	"raw_event": {},
	"payload":   {},
	"type":      {},
	"source":    {},
	"title":     {},
	"vars":      {},
}

func decodeStepConfig(raw []byte, dest any) error {
	if len(raw) == 0 {
		return nil
	}
	return sonic.Unmarshal(raw, dest)
}

// StepError is a validation error that points at one pipeline step so the
// editor can scroll to it. Index is 0-based.
type StepError struct {
	Index int
	Name  string
	Msg   string
}

func (e *StepError) Error() string {
	if e == nil {
		return "step error"
	}
	label := e.Name
	if label == "" {
		label = fmt.Sprintf("%d", e.Index+1)
	}
	if e.Msg == "" {
		return "step " + label
	}
	return "step " + label + ": " + e.Msg
}

func stepErrorf(step Step, index int, format string, args ...any) *StepError {
	return &StepError{Index: index, Name: step.Name, Msg: fmt.Sprintf(format, args...)}
}

// ValidateVarName reports whether name may be assigned by a set step.
func ValidateVarName(name string) error {
	if name == "" {
		return errors.New("variable name is required")
	}
	if !varNamePattern.MatchString(name) {
		return fmt.Errorf("variable name %q must match [A-Za-z_][A-Za-z0-9_]*", name)
	}
	if _, reserved := reservedTemplateKeys[name]; reserved {
		return fmt.Errorf("variable name %q is reserved", name)
	}
	return nil
}

// ValidateSteps checks that every step uses a known action and that
// logic-action configs are well-formed. notify and http_request configs
// are decoded only to reject malformed JSON.
func ValidateSteps(steps []Step) error {
	for i, step := range steps {
		if !KnownAction(step.Action) {
			return stepErrorf(step, i, "unknown action %q", step.Action)
		}
		if err := validateStepConfig(steps, i, step); err != nil {
			return err
		}
	}
	return nil
}

func validateStepConfig(steps []Step, i int, step Step) error {
	switch step.Action {
	case ActionSet:
		return validateSetConfig(step, i)
	case ActionCondition:
		return validateConditionConfig(steps, i, step)
	case ActionStop:
		return validateStopConfig(step, i)
	case ActionNotify:
		return validateNotifyConfig(step, i)
	case ActionHTTPRequest:
		return validateHTTPConfig(step, i)
	default:
		return nil
	}
}

func validateSetConfig(step Step, i int) error {
	var cfg SetConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return stepErrorf(step, i, "decode set config: %v", err)
	}
	if err := ValidateVarName(cfg.Name); err != nil {
		return stepErrorf(step, i, "%s", err.Error())
	}
	return nil
}

func validateConditionConfig(steps []Step, i int, step Step) error {
	var cfg ConditionConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return stepErrorf(step, i, "decode condition config: %v", err)
	}
	if cfg.When == "" {
		return stepErrorf(step, i, "condition when is required")
	}
	return validateOnFalse(steps, i, step, cfg)
}

func validateOnFalse(steps []Step, i int, step Step, cfg ConditionConfig) error {
	onFalse := cfg.OnFalse
	if onFalse == "" {
		onFalse = OnFalseStop
	}
	switch onFalse {
	case OnFalseStop, OnFalseFail, OnFalseSkipNext:
		if cfg.Goto != "" {
			return stepErrorf(step, i, "goto is only valid when on_false is goto")
		}
		return nil
	case OnFalseGoto:
		if cfg.Goto == "" {
			return stepErrorf(step, i, "goto step name is required when on_false is goto")
		}
		if _, err := gotoIndex(steps, i, cfg.Goto); err != nil {
			return stepErrorf(step, i, "%s", err.Error())
		}
		return nil
	default:
		return stepErrorf(step, i, "unknown on_false %q", cfg.OnFalse)
	}
}

func validateStopConfig(step Step, i int) error {
	var cfg StopConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return stepErrorf(step, i, "decode stop config: %v", err)
	}
	return nil
}

func validateNotifyConfig(step Step, i int) error {
	var cfg NotifyConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return stepErrorf(step, i, "decode notify config: %v", err)
	}
	return nil
}

func validateHTTPConfig(step Step, i int) error {
	var cfg HTTPRequestConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return stepErrorf(step, i, "decode http_request config: %v", err)
	}
	return nil
}

// gotoIndex returns the index of a later step named target. The jump must
// be forward so pipelines cannot loop.
func gotoIndex(steps []Step, from int, target string) (int, error) {
	found := -1
	for i := from + 1; i < len(steps); i++ {
		if steps[i].Name != target {
			continue
		}
		if found >= 0 {
			return 0, fmt.Errorf("goto target %q is not unique among later steps", target)
		}
		found = i
	}
	if found < 0 {
		return 0, fmt.Errorf("goto target %q is not a later step", target)
	}
	return found, nil
}

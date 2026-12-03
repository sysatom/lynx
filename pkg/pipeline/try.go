package pipeline

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
)

// TryMode selects how far a dry-run (or live try) executes.
type TryMode string

const (
	// TryModeThrough runs from the start through the selected step, inclusive.
	TryModeThrough TryMode = "through"
	// TryModeOnly evaluates earlier steps only to accumulate vars, then
	// executes the selected step. Earlier notify/http steps are never
	// delivered, even if live delivery is on.
	TryModeOnly TryMode = "only"
)

// TryOptions controls a one-shot editor try run. Results are not stored.
type TryOptions struct {
	Mode      TryMode
	StepIndex int // 0-based inclusive target; out of range means the last step
	Deliver   bool
}

// TryStep is the observed result of one step during a try run.
type TryStep struct {
	Index  int            `json:"index"`
	Name   string         `json:"name"`
	Action ActionKind     `json:"action"`
	Status string         `json:"status"`
	Error  string         `json:"error,omitempty"`
	Detail map[string]any `json:"detail,omitempty"`
}

// TryResult is the in-request trace of a try run. It is not persisted.
type TryResult struct {
	Status    RunStatus      `json:"status"`
	Error     string         `json:"error,omitempty"`
	Delivered bool           `json:"delivered"`
	Steps     []TryStep      `json:"steps"`
	Vars      map[string]any `json:"vars"`
}

// NormalizeTryMode accepts "only"; anything else is through.
func NormalizeTryMode(v string) TryMode {
	if strings.TrimSpace(v) == string(TryModeOnly) {
		return TryModeOnly
	}
	return TryModeThrough
}

func clampTryEnd(length, index int) int {
	if length == 0 {
		return -1
	}
	if index < 0 || index >= length {
		return length - 1
	}
	return index
}

type tryRecorder struct {
	steps []TryStep
	seen  map[int]struct{}
}

func newTryRecorder() *tryRecorder {
	return &tryRecorder{seen: map[int]struct{}{}}
}

func (rec *tryRecorder) add(ts TryStep) {
	rec.steps = append(rec.steps, ts)
	rec.seen[ts.Index] = struct{}{}
}

func (rec *tryRecorder) skipRange(steps []Step, from, to, end int) {
	if to > end+1 {
		to = end + 1
	}
	for i := from; i < to; i++ {
		if _, ok := rec.seen[i]; ok {
			continue
		}
		rec.add(TryStep{Index: i, Name: steps[i].Name, Action: steps[i].Action, Status: "skipped"})
	}
}

// TrySteps executes steps against a RawEvent for the editor. It does not
// insert a pipeline_runs row and does not publish a dead letter. When
// Deliver is false (the default), notify and http_request are rendered
// (and http_request is still checked against the private-network policy)
// but nothing is sent.
func (r *Runner) TrySteps(ctx context.Context, steps []Step, re event.RawEvent, opts TryOptions) (TryResult, error) {
	if err := ValidateSteps(steps); err != nil {
		return TryResult{}, err
	}
	data := templateData(re)
	varsFrom(data)
	end := clampTryEnd(len(steps), opts.StepIndex)
	if end < 0 {
		return TryResult{Status: RunStatusOK, Delivered: opts.Deliver, Vars: copyVars(data)}, nil
	}
	only := NormalizeTryMode(string(opts.Mode)) == TryModeOnly
	rec := newTryRecorder()
	out := r.walkTrySteps(ctx, steps, data, opts.Deliver, only, end, rec)
	out.Delivered = opts.Deliver
	out.Steps = rec.steps
	out.Vars = copyVars(data)
	if out.Status == "" {
		out.Status = RunStatusOK
	}
	return out, nil
}

func (r *Runner) walkTrySteps(ctx context.Context, steps []Step, data map[string]any, deliverAll, only bool, end int, rec *tryRecorder) TryResult {
	i := 0
	for i <= end && i < len(steps) {
		deliver := deliverAll && (!only || i == end)
		ts, next, reason, err := r.tryOneStep(ctx, steps, i, data, deliver)
		if only && i != end && ts.Status != "failed" && ts.Status != "stopped" {
			ts.Status = "setup"
		}
		rec.add(ts)
		if err != nil {
			return TryResult{Status: RunStatusFailed, Error: err.Error()}
		}
		if reason != "" {
			return TryResult{Status: RunStatusStopped, Error: reason}
		}
		if next > i+1 {
			rec.skipRange(steps, i+1, next, end)
		}
		if next > end {
			return TryResult{Status: RunStatusOK}
		}
		i = next
	}
	return TryResult{Status: RunStatusOK}
}

func copyVars(data map[string]any) map[string]any {
	src := varsFrom(data)
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (r *Runner) tryOneStep(ctx context.Context, steps []Step, i int, data map[string]any, deliver bool) (TryStep, int, string, error) {
	step := steps[i]
	ts := TryStep{Index: i, Name: step.Name, Action: step.Action, Status: "ran", Detail: map[string]any{}}
	switch step.Action {
	case ActionNotify:
		detail, err := r.tryNotify(ctx, step, data, deliver)
		ts.Detail = detail
		if err != nil {
			ts.Status = "failed"
			ts.Error = err.Error()
			return ts, i, "", err
		}
		return ts, i + 1, "", nil
	case ActionHTTPRequest:
		detail, err := r.tryHTTPRequest(ctx, step, data, deliver)
		ts.Detail = detail
		if err != nil {
			ts.Status = "failed"
			ts.Error = err.Error()
			return ts, i, "", err
		}
		return ts, i + 1, "", nil
	case ActionSet:
		detail, err := trySet(step, data)
		ts.Detail = detail
		if err != nil {
			ts.Status = "failed"
			ts.Error = err.Error()
			return ts, i, "", err
		}
		return ts, i + 1, "", nil
	case ActionStop:
		detail, reason, err := tryStop(step, data)
		ts.Detail = detail
		if err != nil {
			ts.Status = "failed"
			ts.Error = err.Error()
			return ts, i, "", err
		}
		ts.Status = "stopped"
		return ts, i, reason, nil
	case ActionCondition:
		detail, next, reason, err := tryCondition(step, data, steps, i)
		ts.Detail = detail
		if err != nil {
			ts.Status = "failed"
			ts.Error = err.Error()
			return ts, i, "", err
		}
		if reason != "" {
			ts.Status = "stopped"
			return ts, i, reason, nil
		}
		return ts, next, "", nil
	default:
		err := fmt.Errorf("step %s: unknown action %q", step.Name, step.Action)
		ts.Status = "failed"
		ts.Error = err.Error()
		return ts, i, "", err
	}
}

func (r *Runner) tryNotify(ctx context.Context, step Step, data map[string]any, deliver bool) (map[string]any, error) {
	var cfg NotifyConfig
	detail := map[string]any{"sent": false}
	if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
		return detail, fmt.Errorf("step %s: %w", step.Name, err)
	}
	title, err := render(cfg.Title, data)
	if err != nil {
		return detail, fmt.Errorf("step %s title: %w", step.Name, err)
	}
	body, err := render(cfg.Body, data)
	if err != nil {
		detail["title"] = title
		return detail, fmt.Errorf("step %s body: %w", step.Name, err)
	}
	detail["title"] = title
	detail["body"] = body
	detail["channel"] = cfg.Channel
	if !deliver {
		return detail, nil
	}
	if r.notify == nil {
		return detail, fmt.Errorf("step %s: notifier is not configured", step.Name)
	}
	if err := r.notify.Notify(ctx, title, body, cfg.Channel); err != nil {
		return detail, fmt.Errorf("step %s: %w", step.Name, err)
	}
	detail["sent"] = true
	return detail, nil
}

func (r *Runner) tryHTTPRequest(ctx context.Context, step Step, data map[string]any, deliver bool) (map[string]any, error) {
	var cfg HTTPRequestConfig
	detail := map[string]any{"sent": false}
	if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
		return detail, fmt.Errorf("step %s: %w", step.Name, err)
	}
	urlStr, err := render(cfg.URL, data)
	if err != nil {
		return detail, fmt.Errorf("step %s url: %w", step.Name, err)
	}
	method := cfg.Method
	if method == "" {
		method = http.MethodPost
	}
	body, err := render(cfg.Body, data)
	if err != nil {
		detail["method"] = method
		detail["url"] = urlStr
		return detail, fmt.Errorf("step %s body: %w", step.Name, err)
	}
	detail["method"] = method
	detail["url"] = urlStr
	detail["body"] = body
	if len(cfg.Headers) > 0 {
		detail["headers"] = cfg.Headers
	}
	if r.policy != nil {
		if err := r.policy.CheckURL(urlStr); err != nil {
			detail["blocked"] = true
			return detail, fmt.Errorf("step %s: %w", step.Name, err)
		}
	}
	if !deliver {
		return detail, nil
	}
	if r.http == nil {
		return detail, fmt.Errorf("step %s: http client is not configured", step.Name)
	}
	req := r.http.R().SetContext(ctx).SetHeaders(cfg.Headers)
	if body != "" {
		req.SetBody(body)
	}
	resp, err := req.Execute(method, urlStr)
	if err != nil {
		return detail, fmt.Errorf("step %s: %w", step.Name, err)
	}
	detail["status"] = resp.StatusCode()
	if resp.StatusCode() >= 300 {
		return detail, fmt.Errorf("step %s: status %d", step.Name, resp.StatusCode())
	}
	detail["sent"] = true
	return detail, nil
}

func trySet(step Step, data map[string]any) (map[string]any, error) {
	detail := map[string]any{}
	var cfg SetConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return detail, fmt.Errorf("step %s: %w", step.Name, err)
	}
	if err := ValidateVarName(cfg.Name); err != nil {
		return detail, fmt.Errorf("step %s: %w", step.Name, err)
	}
	value, err := render(cfg.Value, data)
	if err != nil {
		detail["name"] = cfg.Name
		return detail, fmt.Errorf("step %s value: %w", step.Name, err)
	}
	varsFrom(data)[cfg.Name] = value
	detail["name"] = cfg.Name
	detail["value"] = value
	return detail, nil
}

func tryStop(step Step, data map[string]any) (map[string]any, string, error) {
	detail := map[string]any{}
	reason, err := runStop(step, data)
	if err != nil {
		return detail, "", err
	}
	detail["reason"] = reason
	return detail, reason, nil
}

func tryCondition(step Step, data map[string]any, steps []Step, index int) (map[string]any, int, string, error) {
	detail := map[string]any{}
	var cfg ConditionConfig
	if err := decodeStepConfig(step.Config, &cfg); err != nil {
		return detail, 0, "", fmt.Errorf("step %s: %w", step.Name, err)
	}
	if cfg.When == "" {
		return detail, 0, "", fmt.Errorf("step %s: condition when is required", step.Name)
	}
	rendered, err := render(cfg.When, data)
	if err != nil {
		return detail, 0, "", fmt.Errorf("step %s when: %w", step.Name, err)
	}
	detail["when"] = rendered
	onFalse := cfg.OnFalse
	if onFalse == "" {
		onFalse = OnFalseStop
	}
	detail["on_false"] = onFalse
	if cfg.Goto != "" {
		detail["goto"] = cfg.Goto
	}
	matched, err := parseConditionBool(rendered)
	if err != nil {
		return detail, 0, "", fmt.Errorf("step %s: %w", step.Name, err)
	}
	detail["matched"] = matched
	if matched {
		detail["next_index"] = index + 1
		return detail, index + 1, "", nil
	}
	reason, err := render(cfg.Reason, data)
	if err != nil {
		return detail, 0, "", fmt.Errorf("step %s reason: %w", step.Name, err)
	}
	next, stopReason, err := applyOnFalse(step, steps, index, cfg, strings.TrimSpace(reason))
	if err != nil {
		return detail, 0, "", err
	}
	if stopReason != "" {
		detail["reason"] = stopReason
	}
	if stopReason == "" {
		detail["next_index"] = next
	}
	return detail, next, stopReason, nil
}

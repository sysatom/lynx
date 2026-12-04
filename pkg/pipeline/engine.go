package pipeline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"text/template"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/action"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/httpx"
	"resty.dev/v3"
)

// Runner executes matching pipelines for a RawEvent.
type Runner struct {
	defs        DefinitionStore
	notify      Notifier
	http        *resty.Client
	httpTimeout time.Duration
	policy      *action.HTTPPolicy
	runs        RunStore
	catalog     *event.Catalog
	cooldowns   CooldownStore
	retry       RetryConfig
}

// DefinitionStore loads enabled pipelines.
type DefinitionStore interface {
	ListEnabled(ctx context.Context) ([]Definition, error)
}

// RunStore records pipeline runs.
type RunStore interface {
	InsertRun(ctx context.Context, id, pipelineID, rawEventID, status, errMsg string) error
}

// CooldownStore claims a trigger cooldown window for one pipeline,
// event type, and source. A false claimed result means the window is
// still open and the trigger should be recorded as suppressed, not run.
type CooldownStore interface {
	ClaimTrigger(ctx context.Context, pipeline, typ, source string, window time.Duration) (claimed bool, last time.Time, err error)
}

// Notifier delivers in-app or channel notifications.
type Notifier interface {
	Notify(ctx context.Context, title, body, channelID string) error
}

// NewRunner constructs a pipeline runner.
func NewRunner(defs DefinitionStore, notify Notifier, policy *action.HTTPPolicy, runs RunStore, timeout time.Duration) *Runner {
	return &Runner{
		defs:        defs,
		notify:      notify,
		http:        httpx.Resty(timeout, 0),
		httpTimeout: timeout,
		policy:      policy,
		runs:        runs,
	}
}

// WithCatalog uses the same type catalog as Event projection so trigger
// severity matches the Event.Severity written for that RawEvent type.
func (r *Runner) WithHTTPMaxBody(n int64) *Runner {
	r.http = httpx.Resty(r.httpTimeout, n)
	return r
}

func (r *Runner) WithCatalog(c *event.Catalog) *Runner {
	r.catalog = c
	return r
}

// WithCooldown records and enforces per-pipeline trigger cooldowns.
// When unset, cooldown-enabled pipelines run on every match (the same
// behavior as a definition with cooldown disabled).
func (r *Runner) WithCooldown(c CooldownStore) *Runner {
	r.cooldowns = c
	return r
}

// WithRetry sets the global transient backoff policy for http_request
// and external notify steps. The zero value leaves retry disabled.
func (r *Runner) WithRetry(cfg RetryConfig) *Runner {
	r.retry = cfg.Normalize()
	return r
}

func (r *Runner) eventSeverity(typ string) event.Severity {
	if r.catalog != nil {
		return r.catalog.Lookup(typ).Severity
	}
	return event.DefaultCatalog().Lookup(typ).Severity
}

// HandleResult summarizes pipeline execution for outbox ACK/DLQ decisions.
type HandleResult struct {
	Failed []PipelineFailure
}

// PipelineFailure is one failed pipeline run (for DLQ).
type PipelineFailure struct {
	PipelineName string
	RawEventID   string
	Err          error
}

func templateData(re event.RawEvent) map[string]any {
	var payload map[string]any
	if len(re.Payload) > 0 {
		if uerr := sonic.Unmarshal(re.Payload, &payload); uerr != nil {
			payload = map[string]any{}
		}
	}
	return map[string]any{
		"raw_event": re,
		"payload":   payload,
		"type":      re.Type,
		"source":    re.Source,
		"title":     re.Title,
		"icon":      event.IconForSource(re.Source),
		"vars":      map[string]any{},
	}
}

type pipelineRunResult struct {
	runErr    error
	insertErr error
}

func (r *Runner) runPipeline(ctx context.Context, def Definition, re event.RawEvent, data map[string]any) pipelineRunResult {
	runID := re.ID + ":" + def.Name
	status := RunStatusOK
	errMsg := ""
	stopReason, runErr := r.runSteps(ctx, def, data)
	switch {
	case runErr != nil:
		status = RunStatusFailed
		errMsg = runErr.Error()
	case stopReason != "":
		status = RunStatusStopped
		errMsg = stopReason
	}
	if r.runs != nil {
		if ierr := r.runs.InsertRun(ctx, runID, def.Name, re.ID, string(status), errMsg); ierr != nil {
			return pipelineRunResult{runErr: runErr, insertErr: fmt.Errorf("insert run: %w", ierr)}
		}
	}
	return pipelineRunResult{runErr: runErr}
}

func (r *Runner) suppressIfCoolingDown(ctx context.Context, def Definition, re event.RawEvent) (bool, error) {
	window := def.Trigger.CooldownWindow()
	if window == 0 || r.cooldowns == nil {
		return false, nil
	}
	claimed, last, err := r.cooldowns.ClaimTrigger(ctx, def.Name, re.Type, re.Source, window)
	if err != nil {
		return false, fmt.Errorf("claim cooldown: %w", err)
	}
	if claimed {
		return false, nil
	}
	runID := re.ID + ":" + def.Name
	if r.runs != nil {
		if ierr := r.runs.InsertRun(ctx, runID, def.Name, re.ID, string(RunStatusSuppressed), CooldownReason(last, window)); ierr != nil {
			return false, fmt.Errorf("insert run: %w", ierr)
		}
	}
	return true, nil
}

// HandleRawEvent runs all matching pipelines.
// Pipeline step failures are collected for DLQ; sibling pipelines still run.
// A stopped run is not a failure.
func (r *Runner) HandleRawEvent(ctx context.Context, re event.RawEvent) (HandleResult, error) {
	defs, err := r.defs.ListEnabled(ctx)
	if err != nil {
		return HandleResult{}, err
	}
	var result HandleResult
	sev := r.eventSeverity(re.Type)
	for _, def := range defs {
		if !def.Trigger.Matches(re.Type, sev) {
			continue
		}
		skipped, skipErr := r.suppressIfCoolingDown(ctx, def, re)
		if skipErr != nil {
			return result, skipErr
		}
		if skipped {
			continue
		}
		// Each pipeline gets its own template data so set does not leak.
		out := r.runPipeline(ctx, def, re, templateData(re))
		if out.runErr != nil {
			result.Failed = append(result.Failed, PipelineFailure{
				PipelineName: def.Name,
				RawEventID:   re.ID,
				Err:          out.runErr,
			})
		}
		if out.insertErr != nil {
			return result, out.insertErr
		}
	}
	return result, nil
}

// ErrPipelineNotEnabled is returned when TriggerDefinition is asked
// to run a disabled pipeline.
var ErrPipelineNotEnabled = errors.New("pipeline not enabled")

// ErrPipelineTriggerMismatch is returned when TriggerDefinition is
// asked to run a pipeline whose trigger type or severity does not
// match the event.
var ErrPipelineTriggerMismatch = errors.New("pipeline trigger does not match raw event")

// TriggerDefinition runs one enabled pipeline against a RawEvent.
// Unlike HandleRawEvent, it does not scan or run any other pipeline.
// Unlike RunDefinition, a disabled or trigger-mismatched definition
// is an error and is not executed.
func (r *Runner) TriggerDefinition(ctx context.Context, def Definition, re event.RawEvent) (HandleResult, error) {
	if !def.Enabled {
		return HandleResult{}, ErrPipelineNotEnabled
	}
	if !def.Trigger.Matches(re.Type, r.eventSeverity(re.Type)) {
		return HandleResult{}, ErrPipelineTriggerMismatch
	}
	skipped, skipErr := r.suppressIfCoolingDown(ctx, def, re)
	if skipErr != nil {
		return HandleResult{}, skipErr
	}
	if skipped {
		return HandleResult{}, nil
	}
	var result HandleResult
	out := r.runPipeline(ctx, def, re, templateData(re))
	if out.runErr != nil {
		result.Failed = append(result.Failed, PipelineFailure{
			PipelineName: def.Name,
			RawEventID:   re.ID,
			Err:          out.runErr,
		})
	}
	if out.insertErr != nil {
		return result, out.insertErr
	}
	return result, nil
}

// RunDefinition runs one pipeline against a RawEvent, even if the
// definition is disabled or the trigger would not match. Used for
// operator-initiated DLQ retries.
func (r *Runner) RunDefinition(ctx context.Context, def Definition, re event.RawEvent) error {
	out := r.runPipeline(ctx, def, re, templateData(re))
	if out.insertErr != nil {
		if out.runErr != nil {
			return fmt.Errorf("%w (pipeline error: %v)", out.insertErr, out.runErr)
		}
		return out.insertErr
	}
	return out.runErr
}

func (r *Runner) runSteps(ctx context.Context, def Definition, data map[string]any) (string, error) {
	steps := def.Steps
	varsFrom(data)
	for i := 0; i < len(steps); {
		step := steps[i]
		var err error
		switch step.Action {
		case ActionNotify:
			err = r.withStepRetry(ctx, def, func() error { return r.runNotify(ctx, step, data) })
		case ActionHTTPRequest:
			err = r.withStepRetry(ctx, def, func() error { return r.runHTTPRequest(ctx, step, data) })
		case ActionSet:
			err = runSet(step, data)
		case ActionStop:
			reason, stopErr := runStop(step, data)
			if stopErr != nil {
				return "", stopErr
			}
			return reason, nil
		case ActionCondition:
			next, reason, condErr := runCondition(step, data, steps, i)
			if condErr != nil {
				return "", condErr
			}
			if reason != "" {
				return reason, nil
			}
			i = next
			continue
		default:
			err = fmt.Errorf("step %s: unknown action %q", step.Name, step.Action)
		}
		if err != nil {
			return "", err
		}
		i++
	}
	return "", nil
}

func (r *Runner) runNotify(ctx context.Context, step Step, data map[string]any) error {
	var cfg NotifyConfig
	if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	title, err := render(cfg.Title, data)
	if err != nil {
		return fmt.Errorf("step %s title: %w", step.Name, err)
	}
	body, err := render(cfg.Body, data)
	if err != nil {
		return fmt.Errorf("step %s body: %w", step.Name, err)
	}
	if err := r.notify.Notify(ctx, title, body, cfg.Channel); err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	return nil
}

func (r *Runner) runHTTPRequest(ctx context.Context, step Step, data map[string]any) error {
	var cfg HTTPRequestConfig
	if err := sonic.Unmarshal(step.Config, &cfg); err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	urlStr, err := render(cfg.URL, data)
	if err != nil {
		return fmt.Errorf("step %s url: %w", step.Name, err)
	}
	if r.policy != nil {
		if err := r.policy.CheckURL(urlStr); err != nil {
			return fmt.Errorf("step %s: %w", step.Name, err)
		}
	}
	method := cfg.Method
	if method == "" {
		method = http.MethodPost
	}
	body, err := render(cfg.Body, data)
	if err != nil {
		return fmt.Errorf("step %s body: %w", step.Name, err)
	}
	req := r.http.R().
		SetContext(ctx).
		SetHeaders(cfg.Headers)
	if body != "" {
		req.SetBody(body)
	}
	resp, err := req.Execute(method, urlStr)
	if err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	if resp.StatusCode() >= 300 {
		return &StatusError{Status: resp.StatusCode(), Msg: fmt.Sprintf("step %s: status %d", step.Name, resp.StatusCode())}
	}
	return nil
}

func render(tmpl string, data map[string]any) (string, error) {
	if tmpl == "" {
		return "", nil
	}
	t, err := template.New("t").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

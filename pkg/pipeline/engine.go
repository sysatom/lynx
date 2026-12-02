package pipeline

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"text/template"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/action"
	"github.com/sysatom/lynx/pkg/event"
)

// Runner executes matching pipelines for a RawEvent.
type Runner struct {
	defs   DefinitionStore
	notify Notifier
	http   *http.Client
	policy *action.HTTPPolicy
	runs   RunStore
}

// DefinitionStore loads enabled pipelines.
type DefinitionStore interface {
	ListEnabled(ctx context.Context) ([]Definition, error)
}

// RunStore records pipeline runs.
type RunStore interface {
	InsertRun(ctx context.Context, id, pipelineID, rawEventID, status, errMsg string) error
}

// Notifier delivers in-app or channel notifications.
type Notifier interface {
	Notify(ctx context.Context, title, body, channelID string) error
}

// NewRunner constructs a pipeline runner.
func NewRunner(defs DefinitionStore, notify Notifier, policy *action.HTTPPolicy, runs RunStore, timeout time.Duration) *Runner {
	return &Runner{
		defs:   defs,
		notify: notify,
		http:   &http.Client{Timeout: timeout},
		policy: policy,
		runs:   runs,
	}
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

// HandleRawEvent runs all matching pipelines.
// Pipeline step failures are collected for DLQ; sibling pipelines still run.
func (r *Runner) HandleRawEvent(ctx context.Context, re event.RawEvent) (HandleResult, error) {
	defs, err := r.defs.ListEnabled(ctx)
	if err != nil {
		return HandleResult{}, err
	}
	var payload map[string]any
	if len(re.Payload) > 0 {
		if uerr := sonic.Unmarshal(re.Payload, &payload); uerr != nil {
			payload = map[string]any{}
		}
	}
	data := map[string]any{
		"raw_event": re,
		"payload":   payload,
		"type":      re.Type,
		"source":    re.Source,
		"title":     re.Title,
	}
	var result HandleResult
	for _, def := range defs {
		if def.Trigger.Type != "" && def.Trigger.Type != re.Type {
			continue
		}
		runID := re.ID + ":" + def.Name
		status := RunStatusOK
		errMsg := ""
		runErr := r.runSteps(ctx, def.Steps, data)
		if runErr != nil {
			status = RunStatusFailed
			errMsg = runErr.Error()
			result.Failed = append(result.Failed, PipelineFailure{
				PipelineName: def.Name,
				RawEventID:   re.ID,
				Err:          runErr,
			})
		}
		if r.runs != nil {
			if ierr := r.runs.InsertRun(ctx, runID, def.Name, re.ID, string(status), errMsg); ierr != nil {
				return result, fmt.Errorf("insert run: %w", ierr)
			}
		}
	}
	return result, nil
}

func (r *Runner) runSteps(ctx context.Context, steps []Step, data map[string]any) error {
	for _, step := range steps {
		var err error
		switch step.Action {
		case ActionNotify:
			err = r.runNotify(ctx, step, data)
		case ActionHTTPRequest:
			err = r.runHTTPRequest(ctx, step, data)
		default:
			err = fmt.Errorf("step %s: unknown action %q", step.Name, step.Action)
		}
		if err != nil {
			return err
		}
	}
	return nil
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
	var bodyReader io.Reader = http.NoBody
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
	if err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	for k, v := range cfg.Headers {
		req.Header.Set(k, v)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return fmt.Errorf("step %s: %w", step.Name, err)
	}
	_, copyErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	closeErr := resp.Body.Close()
	if copyErr != nil {
		return fmt.Errorf("step %s: read body: %w", step.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("step %s: close body: %w", step.Name, closeErr)
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("step %s: status %d", step.Name, resp.StatusCode)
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

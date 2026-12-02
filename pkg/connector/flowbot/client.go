package flowbot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type run struct {
	Kind      string
	ID        int64
	Name      string
	EventType string
	Occurred  time.Time
	Raw       json.RawMessage
}

type envelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

type namedList struct {
	Name string `json:"name"`
}

type pipelinesData struct {
	Pipelines []namedList `json:"pipelines"`
}

type workflowsData struct {
	Workflows []namedList `json:"workflows"`
}

type runsData struct {
	Runs []json.RawMessage `json:"runs"`
}

type runFields struct {
	ID           int64  `json:"id"`
	PipelineName string `json:"pipeline_name"`
	WorkflowName string `json:"workflow_name"`
	Status       int    `json:"status"`
	CreatedAt    string `json:"created_at"`
	StartedAt    string `json:"started_at"`
	CompletedAt  string `json:"completed_at"`
	Error        string `json:"error"`
}

type client struct {
	rc    *resty.Client
	token string
}

func newClient(endpoint, token string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token}
}

func (c *client) listTerminalRuns(ctx context.Context) ([]run, error) {
	var out []run
	pipelines, err := c.listNames(ctx, "/service/automate/pipeline/list", "pipelines")
	if err != nil {
		return nil, err
	}
	for _, name := range pipelines {
		runs, err := c.listRuns(ctx, "/service/automate/pipeline/runs/"+url.PathEscape(name), "pipeline")
		if err != nil {
			return nil, err
		}
		out = append(out, runs...)
	}
	workflows, err := c.listNames(ctx, "/service/automate/workflow/list", "workflows")
	if err != nil {
		return nil, err
	}
	for _, name := range workflows {
		runs, err := c.listRuns(ctx, "/service/automate/workflow/runs/"+url.PathEscape(name), "workflow")
		if err != nil {
			return nil, err
		}
		out = append(out, runs...)
	}
	return out, nil
}

func (c *client) listNames(ctx context.Context, path, kind string) ([]string, error) {
	raw, err := c.get(ctx, path)
	if err != nil {
		return nil, err
	}
	var names []namedList
	switch kind {
	case "pipelines":
		var data pipelinesData
		if err := sonic.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("flowbot %s decode: %w", path, err)
		}
		names = data.Pipelines
	case "workflows":
		var data workflowsData
		if err := sonic.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("flowbot %s decode: %w", path, err)
		}
		names = data.Workflows
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n.Name != "" {
			out = append(out, n.Name)
		}
	}
	return out, nil
}

func (c *client) listRuns(ctx context.Context, path, kind string) ([]run, error) {
	raw, err := c.get(ctx, path)
	if err != nil {
		return nil, err
	}
	var data runsData
	if err := sonic.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("flowbot %s decode: %w", path, err)
	}
	var out []run
	for _, item := range data.Runs {
		var fields runFields
		if err := sonic.Unmarshal(item, &fields); err != nil {
			return nil, fmt.Errorf("flowbot run decode: %w", err)
		}
		if fields.ID <= 0 {
			continue
		}
		name := fields.PipelineName
		if kind == "workflow" {
			name = fields.WorkflowName
		}
		out = append(out, run{
			Kind:      kind,
			ID:        fields.ID,
			Name:      name,
			EventType: runEventType(kind, fields.Status),
			Occurred:  connector.ParseTime(fields.CompletedAt, fields.StartedAt, fields.CreatedAt),
			Raw:       item,
		})
	}
	return out, nil
}

func (c *client) get(ctx context.Context, path string) (json.RawMessage, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.token).
		SetHeader("X-AccessToken", c.token).
		Get(path)
	if err != nil {
		return nil, fmt.Errorf("flowbot %s: %w", path, err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var env envelope
	if err := sonic.Unmarshal(resp.Bytes(), &env); err != nil {
		return nil, fmt.Errorf("flowbot %s decode: %w", path, err)
	}
	if env.Status != "" && env.Status != "ok" {
		return nil, fmt.Errorf("flowbot %s: status %s", path, env.Status)
	}
	if len(env.Data) == 0 {
		return json.RawMessage(`{}`), nil
	}
	return env.Data, nil
}

func runEventType(kind string, status int) string {
	if kind == "workflow" {
		switch status {
		case workflowDone:
			return TypeWorkflowSucceeded
		case workflowFailed:
			return TypeWorkflowFailed
		default:
			return ""
		}
	}
	switch status {
	case pipelineDone:
		return TypePipelineSucceeded
	case pipelineFailed:
		return TypePipelineFailed
	case pipelineCancel:
		return TypePipelineCanceled
	default:
		return ""
	}
}

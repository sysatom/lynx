package n8n

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type execution struct {
	ID        string
	Status    string
	EventType string
	Occurred  time.Time
	Raw       json.RawMessage
}

type listResponse struct {
	Data       []json.RawMessage `json:"data"`
	NextCursor string            `json:"nextCursor"`
}

type executionFields struct {
	ID        any    `json:"id"`
	Status    string `json:"status"`
	Finished  bool   `json:"finished"`
	StartedAt string `json:"startedAt"`
	StoppedAt string `json:"stoppedAt"`
}

type client struct {
	rc     *resty.Client
	apiKey string
}

func newClient(endpoint, apiKey string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), apiKey: apiKey}
}

func (c *client) listExecutions(ctx context.Context, since time.Time) ([]execution, error) {
	var out []execution
	cursor := ""
	for page := 0; page < 20; page++ {
		req := c.rc.R().
			SetContext(ctx).
			SetHeader("X-N8N-API-KEY", c.apiKey).
			SetQueryParams(map[string]string{"limit": "100"})
		if cursor != "" {
			req.SetQueryParam("cursor", cursor)
		}
		resp, err := req.Get("/api/v1/executions")
		if err != nil {
			return nil, fmt.Errorf("n8n executions: %w", err)
		}
		if err := connector.CheckResponse(resp); err != nil {
			return nil, err
		}
		var env listResponse
		if err := sonic.Unmarshal(resp.Bytes(), &env); err != nil {
			return nil, fmt.Errorf("n8n executions decode: %w", err)
		}
		stop := false
		for _, raw := range env.Data {
			ex, err := parseExecution(raw)
			if err != nil {
				return nil, err
			}
			if ex.ID == "" || ex.EventType == "" {
				continue
			}
			if !since.IsZero() && !ex.Occurred.IsZero() && ex.Occurred.Before(since) {
				stop = true
				continue
			}
			out = append(out, ex)
		}
		if env.NextCursor == "" || stop {
			return out, nil
		}
		cursor = env.NextCursor
	}
	return out, nil
}

func parseExecution(raw json.RawMessage) (execution, error) {
	var fields executionFields
	if err := sonic.Unmarshal(raw, &fields); err != nil {
		return execution{}, fmt.Errorf("n8n execution decode: %w", err)
	}
	id := anyString(fields.ID)
	typ := eventTypeFor(fields.Status)
	occurred := connector.ParseTime(fields.StoppedAt, fields.StartedAt)
	return execution{ID: id, Status: fields.Status, EventType: typ, Occurred: occurred, Raw: raw}, nil
}

func eventTypeFor(status string) string {
	switch status {
	case "success":
		return TypeExecutionSucceeded
	case "error", "crashed":
		return TypeExecutionFailed
	case "canceled":
		return TypeExecutionCanceled
	default:
		return ""
	}
}

func anyString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.0f", t)
	default:
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
}

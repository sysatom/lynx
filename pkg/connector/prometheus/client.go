package prometheus

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type alert struct {
	Key      string
	Name     string
	ActiveAt time.Time
	Raw      json.RawMessage
}

type alertsResponse struct {
	Status string `json:"status"`
	Data   struct {
		Alerts []json.RawMessage `json:"alerts"`
	} `json:"data"`
}

type alertFields struct {
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	State       string            `json:"state"`
	ActiveAt    string            `json:"activeAt"`
	Value       string            `json:"value"`
}

type client struct {
	rc *resty.Client
}

func newClient(endpoint, username, password string) *client {
	rc := connector.NewHTTPClient(endpoint)
	if username != "" || password != "" {
		rc.SetBasicAuth(username, password)
	}
	return &client{rc: rc}
}

func (c *client) listAlerts(ctx context.Context) ([]connector.TransitionRecord[string, alert], error) {
	resp, err := c.rc.R().SetContext(ctx).Get("/api/v1/alerts")
	if err != nil {
		return nil, fmt.Errorf("prometheus alerts: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var env alertsResponse
	if err := sonic.Unmarshal(resp.Bytes(), &env); err != nil {
		return nil, fmt.Errorf("prometheus alerts decode: %w", err)
	}
	if env.Status != "" && env.Status != "success" {
		return nil, fmt.Errorf("prometheus alerts: status %s", env.Status)
	}
	var out []connector.TransitionRecord[string, alert]
	for _, raw := range env.Data.Alerts {
		var fields alertFields
		if err := sonic.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("prometheus alert decode: %w", err)
		}
		key := labelKey(fields.Labels)
		if key == "" {
			continue
		}
		name := fields.Labels["alertname"]
		if name == "" {
			name = fields.Annotations["summary"]
		}
		if name == "" {
			name = key
		}
		state := "pending"
		if fields.State == "firing" {
			state = "firing"
		}
		a := alert{
			Key:      key,
			Name:     name,
			ActiveAt: connector.ParseTime(fields.ActiveAt),
			Raw:      raw,
		}
		out = append(out, connector.TransitionRecord[string, alert]{Key: key, State: state, Value: a})
	}
	return out, nil
}

func labelKey(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+labels[k])
	}
	return strings.Join(parts, ",")
}

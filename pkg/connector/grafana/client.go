package grafana

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type alert struct {
	Fingerprint string
	State       string
	Name        string
	StartsAt    time.Time
	Raw         json.RawMessage
}

type alertFields struct {
	Fingerprint string            `json:"fingerprint"`
	Status      alertStatus       `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    string            `json:"startsAt"`
	EndsAt      string            `json:"endsAt"`
}

type alertStatus struct {
	State string `json:"state"`
}

type client struct {
	rc    *resty.Client
	token string
}

func newClient(endpoint, token string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token}
}

func (c *client) listAlerts(ctx context.Context) ([]connector.TransitionRecord[string, alert], error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetAuthToken(c.token).
		Get("/api/alertmanager/grafana/api/v2/alerts")
	if err != nil {
		return nil, fmt.Errorf("grafana alerts: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var rows []json.RawMessage
	if err := sonic.Unmarshal(resp.Bytes(), &rows); err != nil {
		return nil, fmt.Errorf("grafana alerts decode: %w", err)
	}
	var out []connector.TransitionRecord[string, alert]
	for _, raw := range rows {
		var fields alertFields
		if err := sonic.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("grafana alert decode: %w", err)
		}
		fp := fields.Fingerprint
		if fp == "" {
			continue
		}
		state := fields.Status.State
		if state == "" {
			state = "unprocessed"
		}
		name := fields.Labels["alertname"]
		if name == "" {
			name = fields.Annotations["summary"]
		}
		if name == "" {
			name = fp
		}
		a := alert{
			Fingerprint: fp,
			State:       state,
			Name:        name,
			StartsAt:    connector.ParseTime(fields.StartsAt),
			Raw:         raw,
		}
		out = append(out, connector.TransitionRecord[string, alert]{Key: fp, State: firingState(state), Value: a})
	}
	return out, nil
}

func firingState(state string) string {
	if isFiring(state) {
		return "firing"
	}
	return "resolved"
}

func isFiring(state string) bool {
	return state == "active" || state == "suppressed"
}

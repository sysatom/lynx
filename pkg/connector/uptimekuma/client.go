package uptimekuma

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

// Monitor status values used by Uptime Kuma heartbeats and metrics.
const (
	StatusDown        = 0
	StatusUp          = 1
	StatusPending     = 2
	StatusMaintenance = 3
)

type monitor struct {
	ID     string
	Name   string
	Status int
	Time   time.Time
	Raw    json.RawMessage
}

type client struct {
	rc *resty.Client
}

func newClient(endpoint, token string) *client {
	rc := connector.NewHTTPClient(endpoint)
	if token != "" {
		rc.SetBasicAuth("", token)
	}
	return &client{rc: rc}
}

// fetchMonitors returns every monitor_status gauge from /metrics,
// ordered by monitor id.
func (c *client) fetchMonitors(ctx context.Context) ([]monitor, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Accept", "text/plain").
		Get("/metrics")
	if err != nil {
		return nil, fmt.Errorf("uptimekuma metrics: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	monitors, err := parseMonitorStatus(resp.Bytes())
	if err != nil {
		return nil, err
	}
	sort.Slice(monitors, func(i, j int) bool { return monitors[i].ID < monitors[j].ID })
	return monitors, nil
}

func parseMonitorStatus(body []byte) ([]monitor, error) {
	out := make([]monitor, 0)
	sc := bufio.NewScanner(bytes.NewReader(body))
	// Metrics lines with many tag labels can exceed the default buffer.
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "monitor_status") {
			continue
		}
		m, err := parseMonitorStatusLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("uptimekuma metrics scan: %w", err)
	}
	return out, nil
}

func parseMonitorStatusLine(line string) (monitor, error) {
	rest := strings.TrimPrefix(line, "monitor_status")
	labels := map[string]string{}
	valuePart := rest
	if strings.HasPrefix(rest, "{") {
		end := strings.LastIndex(rest, "}")
		if end < 0 {
			return monitor{}, fmt.Errorf("uptimekuma metrics: unclosed labels in %q", line)
		}
		var err error
		labels, err = parsePrometheusLabels(rest[1:end])
		if err != nil {
			return monitor{}, fmt.Errorf("uptimekuma metrics labels: %w", err)
		}
		valuePart = strings.TrimSpace(rest[end+1:])
	}
	fields := strings.Fields(valuePart)
	if len(fields) == 0 {
		return monitor{}, fmt.Errorf("uptimekuma metrics: missing value in %q", line)
	}
	statusF, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return monitor{}, fmt.Errorf("uptimekuma metrics value: %w", err)
	}
	status := int(statusF)
	id := monitorKey(labels)
	name := labels["monitor_name"]
	if name == "" {
		name = id
	}
	payload := map[string]any{
		"status": status,
	}
	for _, k := range []string{"monitor_id", "monitor_name", "monitor_type", "monitor_url", "monitor_hostname", "monitor_port"} {
		if v := labels[k]; v != "" && v != "null" {
			payload[k] = v
		}
	}
	raw, err := sonic.Marshal(payload)
	if err != nil {
		return monitor{}, fmt.Errorf("uptimekuma metrics payload: %w", err)
	}
	return monitor{ID: id, Name: name, Status: status, Raw: raw}, nil
}

func monitorKey(labels map[string]string) string {
	if id := labels["monitor_id"]; id != "" && id != "null" {
		return id
	}
	parts := []string{
		labels["monitor_name"],
		labels["monitor_type"],
		labels["monitor_url"],
		labels["monitor_hostname"],
		labels["monitor_port"],
	}
	for i, p := range parts {
		if p == "null" {
			parts[i] = ""
		}
	}
	key := strings.Join(parts, "|")
	if key == "||||" || key == "" {
		return "unknown"
	}
	return key
}

// parsePrometheusLabels parses a Prometheus label set body
// (key="value",key2="value2") with escaped quotes and backslashes.
func parsePrometheusLabels(body string) (map[string]string, error) {
	out := map[string]string{}
	i := 0
	for i < len(body) {
		for i < len(body) && (body[i] == ',' || body[i] == ' ' || body[i] == '\t') {
			i++
		}
		if i >= len(body) {
			break
		}
		eq := strings.IndexByte(body[i:], '=')
		if eq < 0 {
			return nil, fmt.Errorf("missing '=' near %q", body[i:])
		}
		key := strings.TrimSpace(body[i : i+eq])
		i += eq + 1
		if i >= len(body) || body[i] != '"' {
			return nil, fmt.Errorf("label %q missing quoted value", key)
		}
		i++
		var val []byte
		for i < len(body) {
			ch := body[i]
			if ch == '\\' {
				if i+1 >= len(body) {
					return nil, fmt.Errorf("truncated escape in label %q", key)
				}
				val = append(val, body[i+1])
				i += 2
				continue
			}
			if ch == '"' {
				i++
				break
			}
			val = append(val, ch)
			i++
		}
		out[key] = string(val)
	}
	return out, nil
}

package metube

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type download struct {
	ID        string
	Title     string
	Status    string
	Timestamp time.Time
	Key       string
	EventType string
	Raw       json.RawMessage
}

type historyResponse struct {
	Done []json.RawMessage `json:"done"`
}

type downloadFields struct {
	ID        any    `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	Error     any    `json:"error"`
	Timestamp any    `json:"timestamp"`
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

func (c *client) history(ctx context.Context) ([]download, error) {
	resp, err := c.rc.R().SetContext(ctx).Get("/history")
	if err != nil {
		return nil, fmt.Errorf("metube history: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var env historyResponse
	if err := sonic.Unmarshal(resp.Bytes(), &env); err != nil {
		return nil, fmt.Errorf("metube history decode: %w", err)
	}
	var out []download
	for _, raw := range env.Done {
		var fields downloadFields
		if err := sonic.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("metube download decode: %w", err)
		}
		id := anyString(fields.ID)
		if id == "" {
			id = fields.URL
		}
		if id == "" {
			continue
		}
		occurred := parseMeTubeTimestamp(fields.Timestamp)
		eventType := eventTypeFor(fields.Status, fields.Error)
		if eventType == "" {
			continue
		}
		out = append(out, download{
			ID:        id,
			Title:     fields.Title,
			Status:    fields.Status,
			Timestamp: occurred,
			Key:       id + ":" + occurred.UTC().Format(time.RFC3339Nano),
			EventType: eventType,
			Raw:       raw,
		})
	}
	return out, nil
}

func eventTypeFor(status string, err any) string {
	if status == "finished" {
		return TypeDownloadFinished
	}
	if status == "error" || hasError(err) {
		return TypeDownloadFailed
	}
	return ""
}

func hasError(err any) bool {
	switch v := err.(type) {
	case nil:
		return false
	case string:
		return v != ""
	default:
		return true
	}
}

func anyString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

// parseMeTubeTimestamp accepts the integer timestamp MeTube stores on
// a DownloadInfo row. Public history samples use Unix nanoseconds;
// coarser units are accepted when the magnitude is smaller.
func parseMeTubeTimestamp(v any) time.Time {
	n, ok := asInt64(v)
	if !ok || n <= 0 {
		return time.Time{}
	}
	switch {
	case n > 1e18:
		return time.Unix(0, n).UTC()
	case n > 1e15:
		return time.Unix(0, n*1000).UTC()
	case n > 1e12:
		return time.Unix(0, n*int64(time.Millisecond)).UTC()
	default:
		return time.Unix(n, 0).UTC()
	}
}

func asInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(t, 10, 64)
		return n, err == nil
	case int64:
		return t, true
	default:
		return 0, false
	}
}

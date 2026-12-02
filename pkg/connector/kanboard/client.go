package kanboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type task struct {
	ID            int64
	Title         string
	Active        bool
	DateCreation  time.Time
	DateCompleted time.Time
	Raw           json.RawMessage
}

type taskMeta struct {
	ID            json.RawMessage `json:"id"`
	Title         string          `json:"title"`
	IsActive      json.RawMessage `json:"is_active"`
	DateCreation  json.RawMessage `json:"date_creation"`
	DateCompleted json.RawMessage `json:"date_completed"`
}

type rpcResponse struct {
	Result []json.RawMessage `json:"result"`
	Error  json.RawMessage   `json:"error"`
}

type client struct {
	rc        *resty.Client
	token     string
	projectID int
}

func newClient(endpoint, token string, projectID int) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token, projectID: projectID}
}

func parseFlexInt(raw json.RawMessage) int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0
	}
	var str string
	if err := sonic.Unmarshal(raw, &str); err == nil {
		n, _ := strconv.ParseInt(strings.TrimSpace(str), 10, 64)
		return n
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func parseFlexBool(raw json.RawMessage, fallback bool) bool {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return fallback
	}
	var b bool
	if err := sonic.Unmarshal(raw, &b); err == nil {
		return b
	}
	var str string
	if err := sonic.Unmarshal(raw, &str); err == nil {
		s = strings.TrimSpace(str)
	}
	switch s {
	case "1", "true", "TRUE":
		return true
	case "0", "false", "FALSE":
		return false
	default:
		return fallback
	}
}

func unixOrZero(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// getTasks calls one getAllTasks status scope (1 open, 0 closed).
func (c *client) getTasks(ctx context.Context, statusID int) ([]task, error) {
	body, err := sonic.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "getAllTasks",
		"params":  map[string]any{"project_id": c.projectID, "status_id": statusID},
	})
	if err != nil {
		return nil, err
	}
	resp, err := c.rc.R().
		SetContext(ctx).
		SetBasicAuth("jsonrpc", c.token).
		SetHeader("Content-Type", "application/json").
		SetBody(body).
		Post("/jsonrpc.php")
	if err != nil {
		return nil, fmt.Errorf("kanboard rpc: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var decoded rpcResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, fmt.Errorf("kanboard rpc decode: %w", err)
	}
	if len(decoded.Error) > 0 && string(decoded.Error) != "null" {
		return nil, errors.New("kanboard rpc error response")
	}
	out := make([]task, 0, len(decoded.Result))
	for _, raw := range decoded.Result {
		var meta taskMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("kanboard task decode: %w", err)
		}
		// status_id 1 is open, 0 is closed; is_active overrides when present.
		active := statusID == 1
		active = parseFlexBool(meta.IsActive, active)
		out = append(out, task{
			ID:            parseFlexInt(meta.ID),
			Title:         meta.Title,
			Active:        active,
			DateCreation:  unixOrZero(parseFlexInt(meta.DateCreation)),
			DateCompleted: unixOrZero(parseFlexInt(meta.DateCompleted)),
			Raw:           raw,
		})
	}
	return out, nil
}

// fetchAfter returns open and closed tasks with id above afterID.
// Pass 0 to return the full project list so later polls can observe
// close and reopen transitions.
func (c *client) fetchAfter(ctx context.Context, afterID int64) ([]task, error) {
	seen := map[int64]bool{}
	var out []task
	for _, statusID := range []int{1, 0} {
		tasks, err := c.getTasks(ctx, statusID)
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			if t.ID <= afterID || seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, nil
}

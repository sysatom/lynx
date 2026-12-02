package transmission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type torrent struct {
	Hash        string
	Name        string
	Status      int
	DateCreated int64
	DoneDate    int64
	PercentDone float64
	Raw         json.RawMessage
}

type torrentMeta struct {
	HashString  string  `json:"hashString"`
	Name        string  `json:"name"`
	Status      int     `json:"status"`
	DateCreated int64   `json:"dateCreated"`
	DoneDate    int64   `json:"doneDate"`
	PercentDone float64 `json:"percentDone"`
}

type rpcResponse struct {
	Result    string `json:"result"`
	Arguments struct {
		Torrents []json.RawMessage `json:"torrents"`
	} `json:"arguments"`
}

type client struct {
	rc        *resty.Client
	rpcURL    string
	username  string
	password  string
	mu        sync.Mutex
	sessionID string
}

func newClient(endpoint, username, password string) *client {
	endpoint = strings.TrimRight(endpoint, "/")
	rpcURL := endpoint
	if !strings.HasSuffix(rpcURL, "/transmission/rpc") {
		rpcURL += "/transmission/rpc"
	}
	return &client{rc: connector.NewHTTPClient(endpoint), rpcURL: rpcURL, username: username, password: password}
}

// torrentGet calls torrent-get, performing the 409 session-id handshake
// Transmission requires before the first real request.
func (c *client) torrentGet(ctx context.Context) ([]torrent, error) {
	body, err := sonic.Marshal(map[string]any{
		"method": "torrent-get",
		"arguments": map[string]any{
			"fields": []string{"hashString", "name", "status", "dateCreated", "doneDate", "percentDone", "totalSize"},
		},
	})
	if err != nil {
		return nil, err
	}
	for attempt := range 2 {
		resp, err := c.request(ctx, body)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode() == 409 {
			c.setSessionID(resp.Header().Get("X-Transmission-Session-Id"))
			if attempt == 0 {
				continue
			}
		}
		if err := connector.CheckResponse(resp); err != nil {
			return nil, err
		}
		return decodeTorrents(resp.Bytes())
	}
	return nil, errors.New("transmission: session handshake did not complete")
}

func (c *client) request(ctx context.Context, body []byte) (*resty.Response, error) {
	req := c.rc.R().SetContext(ctx).SetHeader("Content-Type", "application/json").SetBody(body)
	if c.username != "" {
		req.SetBasicAuth(c.username, c.password)
	}
	if sid := c.getSessionID(); sid != "" {
		req.SetHeader("X-Transmission-Session-Id", sid)
	}
	resp, err := req.Post(c.rpcURL)
	if err != nil {
		return nil, fmt.Errorf("transmission rpc: %w", err)
	}
	return resp, nil
}

func (c *client) getSessionID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessionID
}

func (c *client) setSessionID(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessionID = id
}

func decodeTorrents(raw []byte) ([]torrent, error) {
	var decoded rpcResponse
	if err := sonic.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("transmission rpc decode: %w", err)
	}
	if decoded.Result != "success" {
		return nil, fmt.Errorf("transmission rpc result: %s", decoded.Result)
	}
	out := make([]torrent, 0, len(decoded.Arguments.Torrents))
	for _, item := range decoded.Arguments.Torrents {
		var meta torrentMeta
		if err := sonic.Unmarshal(item, &meta); err != nil {
			return nil, fmt.Errorf("transmission torrent decode: %w", err)
		}
		out = append(out, torrent{
			Hash: meta.HashString, Name: meta.Name, Status: meta.Status,
			DateCreated: meta.DateCreated, DoneDate: meta.DoneDate, PercentDone: meta.PercentDone, Raw: item,
		})
	}
	return out, nil
}

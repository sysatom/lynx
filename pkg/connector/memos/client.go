package memos

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

const pageSize = 50

type memo struct {
	Name       string
	Content    string
	CreateTime time.Time
	Raw        json.RawMessage
}

type memoMeta struct {
	Name       string `json:"name"`
	UID        string `json:"uid"`
	Content    string `json:"content"`
	CreateTime string `json:"createTime"`
}

type listResponse struct {
	Memos         []json.RawMessage `json:"memos"`
	NextPageToken string            `json:"nextPageToken"`
}

type client struct {
	rc    *resty.Client
	token string
}

func newClient(endpoint, token string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token}
}

// fetchPage returns one page of memos, newest first as the API orders them.
func (c *client) fetchPage(ctx context.Context, pageToken string) ([]memo, string, error) {
	req := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.token).
		SetQueryParam("pageSize", fmt.Sprint(pageSize))
	if pageToken != "" {
		req.SetQueryParam("pageToken", pageToken)
	}
	resp, err := req.Get("/api/v1/memos")
	if err != nil {
		return nil, "", fmt.Errorf("memos list: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, "", err
	}
	var decoded listResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, "", fmt.Errorf("memos list decode: %w", err)
	}
	out := make([]memo, 0, len(decoded.Memos))
	for _, raw := range decoded.Memos {
		var meta memoMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, "", fmt.Errorf("memos memo decode: %w", err)
		}
		name := meta.Name
		if name == "" {
			name = meta.UID
		}
		out = append(out, memo{Name: name, Content: meta.Content, CreateTime: connector.ParseTime(meta.CreateTime), Raw: raw})
	}
	return out, decoded.NextPageToken, nil
}

// fetchUntil pages from the newest memo backwards until it reaches a
// memo at or before since, or the pages run out.
func (c *client) fetchUntil(ctx context.Context, since time.Time) ([]memo, error) {
	var out []memo
	token := ""
	for {
		page, next, err := c.fetchPage(ctx, token)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if next == "" || len(page) == 0 {
			return out, nil
		}
		if !since.IsZero() && !page[len(page)-1].CreateTime.After(since) {
			return out, nil
		}
		token = next
	}
}

package karakeep

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

const pageSize = 100

type bookmark struct {
	ID        string
	Title     string
	CreatedAt time.Time
	Raw       json.RawMessage
}

type bookmarkMeta struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Title     string `json:"title"`
	Content   struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	} `json:"content"`
}

type listResponse struct {
	Bookmarks  []json.RawMessage `json:"bookmarks"`
	NextCursor *string           `json:"nextCursor"`
}

type client struct {
	rc     *resty.Client
	apiKey string
}

func newClient(endpoint, apiKey string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), apiKey: apiKey}
}

func (c *client) fetchPage(ctx context.Context, cursor string) ([]bookmark, string, error) {
	req := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.apiKey).
		SetQueryParam("limit", fmt.Sprint(pageSize))
	if cursor != "" {
		req.SetQueryParam("cursor", cursor)
	}
	resp, err := req.Get("/api/v1/bookmarks")
	if err != nil {
		return nil, "", fmt.Errorf("karakeep bookmarks: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, "", err
	}
	var decoded listResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, "", fmt.Errorf("karakeep bookmarks decode: %w", err)
	}
	out := make([]bookmark, 0, len(decoded.Bookmarks))
	for _, raw := range decoded.Bookmarks {
		var meta bookmarkMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, "", fmt.Errorf("karakeep bookmark decode: %w", err)
		}
		title := meta.Title
		if title == "" {
			title = meta.Content.Title
		}
		if title == "" {
			title = meta.Content.URL
		}
		out = append(out, bookmark{ID: meta.ID, Title: title, CreatedAt: connector.ParseTime(meta.CreatedAt), Raw: raw})
	}
	next := ""
	if decoded.NextCursor != nil {
		next = *decoded.NextCursor
	}
	return out, next, nil
}

// fetchBaseline returns the newest page, enough to establish the watermark.
func (c *client) fetchBaseline(ctx context.Context) ([]bookmark, error) {
	bookmarks, _, err := c.fetchPage(ctx, "")
	return bookmarks, err
}

// fetchSince pages from the newest bookmark backwards until it
// reaches a bookmark at or before since, or the pages run out.
func (c *client) fetchSince(ctx context.Context, since time.Time) ([]bookmark, error) {
	var out []bookmark
	cursor := ""
	for {
		page, next, err := c.fetchPage(ctx, cursor)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if next == "" || len(page) == 0 {
			return out, nil
		}
		if !since.IsZero() && !page[len(page)-1].CreatedAt.After(since) {
			return out, nil
		}
		cursor = next
	}
}

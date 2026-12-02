package miniflux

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

const pageSize = 100

type entry struct {
	ID          int64
	Title       string
	PublishedAt time.Time
	Raw         json.RawMessage
}

type entryMeta struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	PublishedAt string `json:"published_at"`
	CreatedAt   string `json:"created_at"`
}

type entriesResponse struct {
	Entries []json.RawMessage `json:"entries"`
}

type client struct {
	rc     *resty.Client
	apiKey string
}

func newClient(endpoint, apiKey string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), apiKey: apiKey}
}

func (c *client) getEntries(ctx context.Context, params map[string]string) ([]entry, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("X-Auth-Token", c.apiKey).
		SetQueryParams(params).
		Get("/v1/entries")
	if err != nil {
		return nil, fmt.Errorf("miniflux entries: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var decoded entriesResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, fmt.Errorf("miniflux entries decode: %w", err)
	}
	out := make([]entry, 0, len(decoded.Entries))
	for _, raw := range decoded.Entries {
		var meta entryMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("miniflux entry decode: %w", err)
		}
		out = append(out, entry{ID: meta.ID, Title: meta.Title, PublishedAt: connector.ParseTime(meta.PublishedAt, meta.CreatedAt), Raw: raw})
	}
	return out, nil
}

// fetchAfter returns every entry with id greater than afterID, ascending.
func (c *client) fetchAfter(ctx context.Context, afterID int64) ([]entry, error) {
	var out []entry
	for {
		page, err := c.getEntries(ctx, map[string]string{
			"order":          "id",
			"direction":      "asc",
			"after_entry_id": strconv.FormatInt(afterID, 10),
			"limit":          strconv.Itoa(pageSize),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < pageSize {
			return out, nil
		}
		afterID = page[len(page)-1].ID
	}
}

// latestID returns the newest entry id, or 0 when there are no entries.
func (c *client) latestID(ctx context.Context) (int64, error) {
	entries, err := c.getEntries(ctx, map[string]string{
		"order":     "id",
		"direction": "desc",
		"limit":     "1",
	})
	if err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, nil
	}
	return entries[0].ID, nil
}

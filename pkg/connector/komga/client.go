package komga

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

type book struct {
	ID          string
	Title       string
	SeriesTitle string
	Created     time.Time
	Raw         json.RawMessage
}

type series struct {
	ID      string
	Title   string
	Created time.Time
	Raw     json.RawMessage
}

type pageEnvelope struct {
	Content []json.RawMessage `json:"content"`
	Last    bool              `json:"last"`
	Number  int               `json:"number"`
}

type bookFields struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SeriesTitle string `json:"seriesTitle"`
	Created     string `json:"created"`
	Metadata    struct {
		Title string `json:"title"`
	} `json:"metadata"`
}

type seriesFields struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Created  string `json:"created"`
	Metadata struct {
		Title string `json:"title"`
	} `json:"metadata"`
}

type client struct {
	rc     *resty.Client
	apiKey string
}

func newClient(endpoint, apiKey string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), apiKey: apiKey}
}

func (c *client) listBooks(ctx context.Context, since time.Time) ([]book, error) {
	var out []book
	err := c.listPages(ctx, "/api/v1/books/list", since, func(raw json.RawMessage) (time.Time, error) {
		var fields bookFields
		if err := sonic.Unmarshal(raw, &fields); err != nil {
			return time.Time{}, fmt.Errorf("komga book decode: %w", err)
		}
		if fields.ID == "" {
			return time.Time{}, nil
		}
		created := connector.ParseTime(fields.Created)
		title := fields.Metadata.Title
		if title == "" {
			title = fields.Name
		}
		out = append(out, book{
			ID:          fields.ID,
			Title:       title,
			SeriesTitle: fields.SeriesTitle,
			Created:     created,
			Raw:         raw,
		})
		return created, nil
	})
	return out, err
}

func (c *client) listSeries(ctx context.Context, since time.Time) ([]series, error) {
	var out []series
	err := c.listPages(ctx, "/api/v1/series/list", since, func(raw json.RawMessage) (time.Time, error) {
		var fields seriesFields
		if err := sonic.Unmarshal(raw, &fields); err != nil {
			return time.Time{}, fmt.Errorf("komga series decode: %w", err)
		}
		if fields.ID == "" {
			return time.Time{}, nil
		}
		created := connector.ParseTime(fields.Created)
		title := fields.Metadata.Title
		if title == "" {
			title = fields.Name
		}
		out = append(out, series{
			ID:      fields.ID,
			Title:   title,
			Created: created,
			Raw:     raw,
		})
		return created, nil
	})
	return out, err
}

func (c *client) listPages(ctx context.Context, path string, since time.Time, consume func(json.RawMessage) (time.Time, error)) error {
	for page := 0; page < 50; page++ {
		resp, err := c.rc.R().
			SetContext(ctx).
			SetHeader("X-API-Key", c.apiKey).
			SetHeader("Content-Type", "application/json").
			SetQueryParams(map[string]string{
				"page": fmt.Sprintf("%d", page),
				"size": fmt.Sprintf("%d", pageSize),
				"sort": "createdDate,desc",
			}).
			SetBody(map[string]any{}).
			Post(path)
		if err != nil {
			return fmt.Errorf("komga %s: %w", path, err)
		}
		if err := connector.CheckResponse(resp); err != nil {
			return err
		}
		var env pageEnvelope
		if err := sonic.Unmarshal(resp.Bytes(), &env); err != nil {
			return fmt.Errorf("komga %s decode: %w", path, err)
		}
		stop := false
		for _, raw := range env.Content {
			created, err := consume(raw)
			if err != nil {
				return err
			}
			if !since.IsZero() && !created.IsZero() && created.Before(since) {
				stop = true
			}
		}
		if env.Last || stop || len(env.Content) == 0 {
			return nil
		}
	}
	return nil
}

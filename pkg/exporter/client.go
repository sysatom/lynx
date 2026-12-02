// Package exporter is the shared ingest HTTP client SDK for exporter CLIs.
package exporter

import (
	"context"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
	"resty.dev/v3"
)

// Client posts ingest items to a lynx server.
type Client struct {
	BaseURL string
	Token   string

	rc *resty.Client
}

// NewClient constructs an ingest client.
func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL: baseURL,
		Token:   token,
		rc:      resty.New().SetTimeout(30 * time.Second),
	}
}

type ingestRequest struct {
	Events []event.IngestItem `json:"events"`
}

type ingestResponse struct {
	Results []event.WriteResult `json:"results"`
}

// Ingest posts one or more items.
func (c *Client) Ingest(ctx context.Context, items ...event.IngestItem) ([]event.WriteResult, error) {
	body, err := sonic.Marshal(ingestRequest{Events: items})
	if err != nil {
		return nil, err
	}
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.Token).
		SetHeader("Content-Type", "application/json").
		SetBody(body).
		Post(c.BaseURL + "/api/v1/ingest/events")
	if err != nil {
		return nil, err
	}
	raw := resp.Bytes()
	if resp.StatusCode() >= 300 {
		return nil, fmt.Errorf("ingest status %d: %s", resp.StatusCode(), string(raw))
	}
	var out ingestResponse
	if err := sonic.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

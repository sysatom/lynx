// Package exporter is the shared ingest HTTP client SDK for exporter CLIs.
package exporter

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
)

// Client posts ingest items to a lynx server.
type Client struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

// NewClient constructs an ingest client.
func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL:    baseURL,
		Token:      token,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/ingest/events", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ingest status %d: %s", resp.StatusCode, string(raw))
	}
	var out ingestResponse
	if err := sonic.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

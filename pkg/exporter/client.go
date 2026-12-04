// Package exporter is the shared ingest HTTP client SDK for exporter CLIs.
package exporter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/httpx"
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
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		rc:      httpx.Resty(30*time.Second, 0),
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
	return c.IngestKeyed(ctx, "", items...)
}

// IngestKeyed posts items with an optional Idempotency-Key header
// (max 256 characters, same as the ingest API).
func (c *Client) IngestKeyed(ctx context.Context, idempotencyKey string, items ...event.IngestItem) ([]event.WriteResult, error) {
	body, err := sonic.Marshal(ingestRequest{Events: items})
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req := c.rc.R().
			SetContext(ctx).
			SetHeader("Authorization", "Bearer "+c.Token).
			SetHeader("Content-Type", "application/json").
			SetBody(body)
		if key := strings.TrimSpace(idempotencyKey); key != "" {
			if len(key) > 256 {
				key = key[:256]
			}
			req.SetHeader("Idempotency-Key", key)
		}
		resp, err := req.Post(c.BaseURL + "/api/v1/ingest/events")
		if err != nil {
			return nil, err
		}
		raw := resp.Bytes()
		if resp.StatusCode() == 503 {
			lastErr = fmt.Errorf("ingest status %d: %s", resp.StatusCode(), string(raw))
			if attempt == 2 {
				return nil, lastErr
			}
			if err := sleepRetry(ctx, resp.Header().Get("Retry-After")); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode() >= 300 {
			return nil, fmt.Errorf("ingest status %d: %s", resp.StatusCode(), string(raw))
		}
		var out ingestResponse
		if err := sonic.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		return out.Results, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("ingest failed")
}

func sleepRetry(ctx context.Context, retryAfter string) error {
	d := 5 * time.Second
	if n, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && n >= 0 {
		d = time.Duration(n) * time.Second
	}
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type heartbeatRequest struct {
	Source string `json:"source"`
}

// Heartbeat posts process liveness for source so the Apps page can
// show the exporter as Connected while this CLI is running.
func (c *Client) Heartbeat(ctx context.Context, source string) error {
	body, err := sonic.Marshal(heartbeatRequest{Source: source})
	if err != nil {
		return err
	}
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.Token).
		SetHeader("Content-Type", "application/json").
		SetBody(body).
		Post(c.BaseURL + "/api/v1/ingest/heartbeat")
	if err != nil {
		return err
	}
	if resp.StatusCode() >= 300 {
		return fmt.Errorf("heartbeat status %d: %s", resp.StatusCode(), string(resp.Bytes()))
	}
	return nil
}

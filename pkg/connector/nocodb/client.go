package nocodb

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

type record struct {
	ID        string
	Title     string
	CreatedAt time.Time
	Raw       json.RawMessage
}

type listResponse struct {
	List     []json.RawMessage `json:"list"`
	PageInfo struct {
		IsLastPage bool `json:"isLastPage"`
	} `json:"pageInfo"`
}

type client struct {
	rc      *resty.Client
	token   string
	tableID string
	viewID  string
}

func newClient(endpoint, token, tableID, viewID string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token, tableID: tableID, viewID: viewID}
}

func (c *client) fetchPage(ctx context.Context, offset int) ([]record, bool, error) {
	req := c.rc.R().
		SetContext(ctx).
		SetHeader("xc-token", c.token).
		SetQueryParams(map[string]string{
			"limit":  strconv.Itoa(pageSize),
			"offset": strconv.Itoa(offset),
			// Newest first, so paging order is deterministic and the
			// baseline watermark is established over the newest rows.
			"sort": "-CreatedAt",
		})
	if c.viewID != "" {
		req.SetQueryParam("viewId", c.viewID)
	}
	resp, err := req.Get("/api/v2/tables/" + c.tableID + "/records")
	if err != nil {
		return nil, true, fmt.Errorf("nocodb records: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, true, err
	}
	var decoded listResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, true, fmt.Errorf("nocodb records decode: %w", err)
	}
	out := make([]record, 0, len(decoded.List))
	for _, raw := range decoded.List {
		rec, err := decodeRecord(raw)
		if err != nil {
			return nil, true, err
		}
		out = append(out, rec)
	}
	return out, decoded.PageInfo.IsLastPage, nil
}

func decodeRecord(raw json.RawMessage) (record, error) {
	var fields map[string]any
	if err := sonic.Unmarshal(raw, &fields); err != nil {
		return record{}, fmt.Errorf("nocodb record decode: %w", err)
	}
	// Id, Title, and CreatedAt are the field names the Data API
	// documents; other columns stay in the raw payload only.
	var id string
	switch v := fields["Id"].(type) {
	case string:
		id = v
	case float64:
		id = strconv.FormatInt(int64(v), 10)
	}
	created, _ := fields["CreatedAt"].(string)
	title, _ := fields["Title"].(string)
	return record{ID: id, Title: title, CreatedAt: connector.ParseTime(created), Raw: raw}, nil
}

// fetchAll pages the whole configured table; the framework filters
// the result against the saved watermark.
func (c *client) fetchAll(ctx context.Context) ([]record, error) {
	var out []record
	for offset := 0; ; offset += pageSize {
		page, last, err := c.fetchPage(ctx, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if last || len(page) < pageSize {
			return out, nil
		}
	}
}

package fireflyiii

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

const pageSize = 50

type transaction struct {
	ID          int64
	Description string
	CreatedAt   time.Time
	Raw         json.RawMessage
}

type transactionMeta struct {
	ID         string `json:"id"`
	Attributes struct {
		CreatedAt    string `json:"created_at"`
		Transactions []struct {
			Description string `json:"description"`
			Date        string `json:"date"`
			Type        string `json:"type"`
		} `json:"transactions"`
	} `json:"attributes"`
}

type listResponse struct {
	Data []json.RawMessage `json:"data"`
	Meta struct {
		Pagination struct {
			TotalPages  int `json:"total_pages"`
			CurrentPage int `json:"current_page"`
		} `json:"pagination"`
	} `json:"meta"`
}

type client struct {
	rc    *resty.Client
	token string
}

func newClient(endpoint, token string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token}
}

func (c *client) fetchPage(ctx context.Context, page int) ([]transaction, int, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.token).
		SetQueryParams(map[string]string{
			"limit": strconv.Itoa(pageSize),
			"page":  strconv.Itoa(page),
		}).
		Get("/api/v1/transactions")
	if err != nil {
		return nil, 0, fmt.Errorf("fireflyiii transactions: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, 0, err
	}
	var decoded listResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, 0, fmt.Errorf("fireflyiii transactions decode: %w", err)
	}
	out := make([]transaction, 0, len(decoded.Data))
	for _, raw := range decoded.Data {
		var meta transactionMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, 0, fmt.Errorf("fireflyiii transaction decode: %w", err)
		}
		id, err := strconv.ParseInt(meta.ID, 10, 64)
		if err != nil {
			continue
		}
		description := ""
		var occurred time.Time
		if len(meta.Attributes.Transactions) > 0 {
			description = meta.Attributes.Transactions[0].Description
			occurred = connector.ParseTime(meta.Attributes.Transactions[0].Date)
		}
		if created := connector.ParseTime(meta.Attributes.CreatedAt); !created.IsZero() {
			occurred = created
		}
		out = append(out, transaction{ID: id, Description: description, CreatedAt: occurred, Raw: raw})
	}
	return out, decoded.Meta.Pagination.TotalPages, nil
}

// fetchAfter pages transactions and returns records above afterID.
// Pages are newest first, so paging stops once a page runs out or
// every id on it is at or below the watermark.
func (c *client) fetchAfter(ctx context.Context, afterID int64) ([]transaction, error) {
	var out []transaction
	for page := 1; ; page++ {
		records, totalPages, err := c.fetchPage(ctx, page)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			if r.ID > afterID {
				out = append(out, r)
			}
		}
		if len(records) == 0 || (totalPages > 0 && page >= totalPages) {
			return out, nil
		}
		if afterID > 0 && len(records) > 0 {
			allBelow := true
			for _, r := range records {
				if r.ID > afterID {
					allBelow = false
					break
				}
			}
			if allBelow {
				return out, nil
			}
		}
	}
}

func (c *client) latestID(ctx context.Context) (int64, error) {
	records, _, err := c.fetchPage(ctx, 1)
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, r := range records {
		if r.ID > latest {
			latest = r.ID
		}
	}
	return latest, nil
}

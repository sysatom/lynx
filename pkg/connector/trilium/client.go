package trilium

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type note struct {
	ID        string
	Title     string
	CreatedAt time.Time
	Raw       json.RawMessage
}

type noteMeta struct {
	NoteID         string `json:"noteId"`
	Title          string `json:"title"`
	UTCDateCreated string `json:"utcDateCreated"`
	DateCreated    string `json:"dateCreated"`
}

type searchResponse struct {
	Results []json.RawMessage `json:"results"`
}

type client struct {
	rc    *resty.Client
	token string
}

func newClient(endpoint, token string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token}
}

// fetchAll searches ETAPI for notes ordered by creation date. The
// search result is the incremental window: the framework filters it
// against the saved watermark. ETAPI rejects a missing or empty
// search parameter, so the query is "*", which real-world ETAPI
// clients use to match every note.
func (c *client) fetchAll(ctx context.Context) ([]note, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", c.token).
		SetQueryParams(map[string]string{
			"search":               "*",
			"fastSearch":           "false",
			"includeArchivedNotes": "false",
			"orderBy":              "dateCreated",
			"orderDirection":       "desc",
		}).
		Get("/etapi/notes")
	if err != nil {
		return nil, fmt.Errorf("trilium notes: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var decoded searchResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, fmt.Errorf("trilium notes decode: %w", err)
	}
	out := make([]note, 0, len(decoded.Results))
	for _, raw := range decoded.Results {
		var meta noteMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("trilium note decode: %w", err)
		}
		out = append(out, note{
			ID:        meta.NoteID,
			Title:     meta.Title,
			CreatedAt: connector.ParseTime(meta.UTCDateCreated, meta.DateCreated),
			Raw:       raw,
		})
	}
	return out, nil
}

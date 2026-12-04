package gitea

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

const pageSize = 50

type record struct {
	ID        int64
	Repo      string
	Kind      string
	Title     string
	State     string
	Merged    bool
	CreatedAt time.Time
	UpdatedAt time.Time
	ClosedAt  time.Time
	MergedAt  time.Time
	Raw       json.RawMessage
}

type recordMeta struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	State       string `json:"state"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	ClosedAt    string `json:"closed_at"`
	PullRequest *struct {
		Merged   bool   `json:"merged"`
		MergedAt string `json:"merged_at"`
	} `json:"pull_request"`
}

type client struct {
	rc    *resty.Client
	token string
	repos []string
}

func newClient(endpoint, token string, repos []string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token, repos: repos}
}

func (c *client) fetchKind(ctx context.Context, repo, kind string, page int) ([]record, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "token "+c.token).
		SetQueryParams(map[string]string{
			"state": "all",
			"type":  kind,
			"limit": strconv.Itoa(pageSize),
			"page":  strconv.Itoa(page),
		}).
		Get("/api/v1/repos/" + repo + "/issues")
	if err != nil {
		return nil, fmt.Errorf("gitea issues: %w", err)
	}
	// Gitea returns 404 when the Issues or Pull Requests unit is
	// disabled, when issues use an external tracker, or when a mirror
	// has no local pulls. Skip that kind for this repo instead of
	// failing the whole poll.
	if resp.StatusCode() == http.StatusNotFound {
		return nil, nil
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var rawList []json.RawMessage
	if err := sonic.Unmarshal(resp.Bytes(), &rawList); err != nil {
		return nil, fmt.Errorf("gitea issues decode: %w", err)
	}
	out := make([]record, 0, len(rawList))
	for _, raw := range rawList {
		var meta recordMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("gitea issue decode: %w", err)
		}
		rec := record{
			ID: meta.ID, Repo: repo, Kind: kind, Title: meta.Title, State: meta.State,
			CreatedAt: connector.ParseTime(meta.CreatedAt),
			UpdatedAt: connector.ParseTime(meta.UpdatedAt),
			ClosedAt:  connector.ParseTime(meta.ClosedAt),
			Raw:       raw,
		}
		if meta.PullRequest != nil {
			rec.Merged = meta.PullRequest.Merged
			rec.MergedAt = connector.ParseTime(meta.PullRequest.MergedAt)
		}
		out = append(out, rec)
	}
	return out, nil
}

// fetchAfter pages every configured repository (issues and pull
// requests) and returns records with id above afterID. Pass 0 to
// return the full list so later polls can observe state transitions.
func (c *client) fetchAfter(ctx context.Context, afterID int64) ([]record, error) {
	var out []record
	for _, repo := range c.repos {
		for _, kind := range []string{"issues", "pulls"} {
			for page := 1; ; page++ {
				records, err := c.fetchKind(ctx, repo, kind, page)
				if err != nil {
					return nil, err
				}
				for _, r := range records {
					if r.ID > afterID {
						out = append(out, r)
					}
				}
				if len(records) < pageSize {
					break
				}
			}
		}
	}
	return out, nil
}

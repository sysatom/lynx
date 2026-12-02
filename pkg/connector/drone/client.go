package drone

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

type build struct {
	ID       int64
	Repo     string
	Number   int
	Status   string
	Created  time.Time
	Started  time.Time
	Finished time.Time
	Raw      json.RawMessage
}

type buildMeta struct {
	ID       int64  `json:"id"`
	Number   int    `json:"number"`
	Status   string `json:"status"`
	Created  int64  `json:"created"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished"`
}

type client struct {
	rc    *resty.Client
	token string
	repos []string
}

func newClient(endpoint, token string, repos []string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token, repos: repos}
}

func (c *client) fetchRepoPage(ctx context.Context, repo string, page int) ([]build, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.token).
		SetQueryParams(map[string]string{
			"page":     strconv.Itoa(page),
			"per_page": strconv.Itoa(pageSize),
		}).
		Get("/api/repos/" + repo + "/builds")
	if err != nil {
		return nil, fmt.Errorf("drone builds: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var rawList []json.RawMessage
	if err := sonic.Unmarshal(resp.Bytes(), &rawList); err != nil {
		return nil, fmt.Errorf("drone builds decode: %w", err)
	}
	out := make([]build, 0, len(rawList))
	for _, raw := range rawList {
		var meta buildMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("drone build decode: %w", err)
		}
		out = append(out, build{
			ID: meta.ID, Repo: repo, Number: meta.Number, Status: meta.Status,
			Created: unixOrZero(meta.Created), Started: unixOrZero(meta.Started), Finished: unixOrZero(meta.Finished), Raw: raw,
		})
	}
	return out, nil
}

// fetchAll pages every configured repository's builds.
func (c *client) fetchAll(ctx context.Context) ([]build, error) {
	var out []build
	for _, repo := range c.repos {
		for page := 1; ; page++ {
			builds, err := c.fetchRepoPage(ctx, repo, page)
			if err != nil {
				return nil, err
			}
			out = append(out, builds...)
			if len(builds) < pageSize {
				break
			}
		}
	}
	return out, nil
}

func unixOrZero(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

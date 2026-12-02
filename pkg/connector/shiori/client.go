package shiori

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type bookmark struct {
	ID       int64
	Title    string
	URL      string
	Modified time.Time
	Raw      json.RawMessage
}

type bookmarkMeta struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Modified string `json:"modified"`
}

// bookmarksResponse is the paginated envelope GET /api/bookmarks
// returns, per the upstream API documentation.
type bookmarksResponse struct {
	Bookmarks []json.RawMessage `json:"bookmarks"`
	MaxPage   int               `json:"maxPage"`
	Page      int               `json:"page"`
}

type loginResponse struct {
	Session string `json:"session"`
}

type client struct {
	rc       *resty.Client
	username string
	password string
}

func newClient(endpoint, username, password string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), username: username, password: password}
}

// login performs the Shiori session login the legacy API requires
// before any bookmark request.
func (c *client) login(ctx context.Context) (string, error) {
	body, err := sonic.Marshal(map[string]any{
		"username": c.username,
		"password": c.password,
		"remember": true,
		"owner":    true,
	})
	if err != nil {
		return "", err
	}
	resp, err := c.rc.R().SetContext(ctx).SetHeader("Content-Type", "application/json").SetBody(body).Post("/api/login")
	if err != nil {
		return "", fmt.Errorf("shiori login: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return "", err
	}
	var decoded loginResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return "", fmt.Errorf("shiori login decode: %w", err)
	}
	if decoded.Session == "" {
		return "", errors.New("shiori login: empty session")
	}
	return decoded.Session, nil
}

func (c *client) fetchPage(ctx context.Context, session string, page int) (bookmarksResponse, error) {
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("X-Session-Id", session).
		SetQueryParam("page", strconv.Itoa(page)).
		Get("/api/bookmarks")
	if err != nil {
		return bookmarksResponse{}, fmt.Errorf("shiori bookmarks: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return bookmarksResponse{}, err
	}
	var decoded bookmarksResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return bookmarksResponse{}, fmt.Errorf("shiori bookmarks decode: %w", err)
	}
	return decoded, nil
}

// fetchAfter logs in and pages through every bookmark page,
// returning bookmarks with id above afterID.
func (c *client) fetchAfter(ctx context.Context, afterID int64) ([]bookmark, error) {
	session, err := c.login(ctx)
	if err != nil {
		return nil, err
	}
	var out []bookmark
	for page := 1; ; page++ {
		resp, err := c.fetchPage(ctx, session, page)
		if err != nil {
			return nil, err
		}
		for _, raw := range resp.Bookmarks {
			var meta bookmarkMeta
			if err := sonic.Unmarshal(raw, &meta); err != nil {
				return nil, fmt.Errorf("shiori bookmark decode: %w", err)
			}
			if meta.ID <= afterID {
				continue
			}
			out = append(out, bookmark{ID: meta.ID, Title: meta.Title, URL: meta.URL, Modified: connector.ParseTime(meta.Modified), Raw: raw})
		}
		if resp.MaxPage <= 0 || page >= resp.MaxPage {
			return out, nil
		}
	}
}

func (c *client) latestID(ctx context.Context) (int64, error) {
	bookmarks, err := c.fetchAfter(ctx, 0)
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, b := range bookmarks {
		if b.ID > latest {
			latest = b.ID
		}
	}
	return latest, nil
}

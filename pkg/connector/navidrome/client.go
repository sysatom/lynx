package navidrome

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type album struct {
	ID      string
	Name    string
	Artist  string
	Created time.Time
	Raw     json.RawMessage
}

type subsonicResponse struct {
	SubsonicResponse struct {
		Status string `json:"status"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		AlbumList2 struct {
			Album []json.RawMessage `json:"album"`
		} `json:"albumList2"`
	} `json:"subsonic-response"`
}

type albumFields struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Artist  string `json:"artist"`
	Created any    `json:"created"`
}

type client struct {
	rc       *resty.Client
	username string
	apiKey   string
	password string
}

func newClient(endpoint, username, apiKey, password string) *client {
	return &client{
		rc:       connector.NewHTTPClient(endpoint),
		username: username,
		apiKey:   apiKey,
		password: password,
	}
}

func (c *client) newestAlbums(ctx context.Context) ([]album, error) {
	req := c.rc.R().SetContext(ctx).SetQueryParams(map[string]string{
		"type":   "newest",
		"size":   "500",
		"offset": "0",
		"f":      "json",
		"v":      "1.16.1",
		"c":      "lynx",
		"u":      c.username,
	})
	if err := c.applyAuth(req); err != nil {
		return nil, err
	}
	resp, err := req.Get("/rest/getAlbumList2.view")
	if err != nil {
		return nil, fmt.Errorf("navidrome getAlbumList2: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var env subsonicResponse
	if err := sonic.Unmarshal(resp.Bytes(), &env); err != nil {
		return nil, fmt.Errorf("navidrome getAlbumList2 decode: %w", err)
	}
	if env.SubsonicResponse.Status != "" && env.SubsonicResponse.Status != "ok" {
		msg := "navidrome getAlbumList2: status " + env.SubsonicResponse.Status
		if env.SubsonicResponse.Error != nil && env.SubsonicResponse.Error.Message != "" {
			msg = "navidrome getAlbumList2: " + env.SubsonicResponse.Error.Message
		}
		return nil, errorsOr(msg)
	}
	var out []album
	for _, raw := range env.SubsonicResponse.AlbumList2.Album {
		var fields albumFields
		if err := sonic.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("navidrome album decode: %w", err)
		}
		if fields.ID == "" {
			continue
		}
		out = append(out, album{
			ID:      fields.ID,
			Name:    fields.Name,
			Artist:  fields.Artist,
			Created: parseCreated(fields.Created),
			Raw:     raw,
		})
	}
	return out, nil
}

func errorsOr(msg string) error { return fmt.Errorf("%s", msg) }

func (c *client) applyAuth(req *resty.Request) error {
	if c.apiKey != "" {
		req.SetQueryParam("apiKey", c.apiKey)
		return nil
	}
	salt, err := randomSalt()
	if err != nil {
		return err
	}
	sum := md5.Sum([]byte(c.password + salt))
	req.SetQueryParam("s", salt)
	req.SetQueryParam("t", hex.EncodeToString(sum[:]))
	return nil
}

func randomSalt() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("navidrome salt: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func parseCreated(v any) time.Time {
	switch t := v.(type) {
	case string:
		if parsed := connector.ParseTime(t); !parsed.IsZero() {
			return parsed
		}
		if n, err := strconv.ParseInt(t, 10, 64); err == nil {
			return unixGuess(n)
		}
	case float64:
		return unixGuess(int64(t))
	}
	return time.Time{}
}

func unixGuess(n int64) time.Time {
	if n > 1e12 {
		return time.Unix(0, n*int64(time.Millisecond)).UTC()
	}
	if n > 0 {
		return time.Unix(n, 0).UTC()
	}
	return time.Time{}
}

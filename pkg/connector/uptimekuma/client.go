package uptimekuma

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

// Monitor status values used by Uptime Kuma heartbeats.
const (
	StatusDown        = 0
	StatusUp          = 1
	StatusPending     = 2
	StatusMaintenance = 3
)

type monitor struct {
	ID     string
	Name   string
	Status int
	Time   time.Time
	Raw    json.RawMessage
}

type heartbeatMeta struct {
	Status int    `json:"status"`
	Time   string `json:"time"`
}

type heartbeatResponse struct {
	HeartbeatList map[string][]json.RawMessage `json:"heartbeatList"`
}

type statusPageResponse struct {
	PublicGroupList []struct {
		MonitorList []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"monitorList"`
	} `json:"publicGroupList"`
}

type client struct {
	rc   *resty.Client
	slug string
}

func newClient(endpoint, slug string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), slug: slug}
}

func (c *client) fetchNames(ctx context.Context) (map[string]string, error) {
	resp, err := c.rc.R().SetContext(ctx).Get("/api/status-page/" + c.slug)
	if err != nil {
		return nil, fmt.Errorf("uptimekuma status page: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var decoded statusPageResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, fmt.Errorf("uptimekuma status page decode: %w", err)
	}
	names := map[string]string{}
	for _, group := range decoded.PublicGroupList {
		for _, m := range group.MonitorList {
			names[fmt.Sprint(m.ID)] = m.Name
		}
	}
	return names, nil
}

// fetchMonitors returns the latest heartbeat of every monitor on the
// status page, ordered by monitor id.
func (c *client) fetchMonitors(ctx context.Context) ([]monitor, error) {
	names, err := c.fetchNames(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.rc.R().SetContext(ctx).Get("/api/status-page/heartbeat/" + c.slug)
	if err != nil {
		return nil, fmt.Errorf("uptimekuma heartbeats: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var decoded heartbeatResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, fmt.Errorf("uptimekuma heartbeats decode: %w", err)
	}
	out := make([]monitor, 0, len(decoded.HeartbeatList))
	for id, heartbeats := range decoded.HeartbeatList {
		latest, ok, err := latestHeartbeat(heartbeats)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		latest.ID = id
		latest.Name = names[id]
		out = append(out, latest)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func latestHeartbeat(heartbeats []json.RawMessage) (monitor, bool, error) {
	var latest monitor
	found := false
	for _, raw := range heartbeats {
		var meta heartbeatMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return monitor{}, false, fmt.Errorf("uptimekuma heartbeat decode: %w", err)
		}
		at := connector.ParseTime(meta.Time)
		if !found || at.After(latest.Time) {
			latest = monitor{Status: meta.Status, Time: at, Raw: raw}
			found = true
		}
	}
	return latest, found, nil
}

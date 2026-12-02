package netalertx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type device struct {
	MAC            string
	Name           string
	Present        bool
	LastConnection time.Time
	Raw            json.RawMessage
}

// devicesResponse is the documented NetAlertX Devices collection
// envelope for GET /devices.
type devicesResponse struct {
	Success bool              `json:"success"`
	Devices []json.RawMessage `json:"devices"`
}

type deviceMeta struct {
	MAC            string `json:"devMAC"`
	Name           string `json:"devName"`
	Status         string `json:"devStatus"`
	LastConnection string `json:"devLastConnection"`
}

type client struct {
	rc    *resty.Client
	token string
}

func newClient(endpoint, token string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), token: token}
}

// fetchDevices returns the current device list from the NetAlertX
// Devices collection API (GET /devices on the API server, Bearer
// token). Presence is the documented devStatus field: "online"
// means the device is present.
func (c *client) fetchDevices(ctx context.Context) ([]device, error) {
	req := c.rc.R().SetContext(ctx)
	if c.token != "" {
		req.SetHeader("Authorization", "Bearer "+c.token)
	}
	resp, err := req.Get("/devices")
	if err != nil {
		return nil, fmt.Errorf("netalertx devices: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var decoded devicesResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return nil, fmt.Errorf("netalertx devices decode: %w", err)
	}
	if !decoded.Success {
		return nil, errors.New("netalertx devices: unsuccessful response")
	}
	out := make([]device, 0, len(decoded.Devices))
	for _, raw := range decoded.Devices {
		var meta deviceMeta
		if err := sonic.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("netalertx device decode: %w", err)
		}
		if meta.MAC == "" {
			continue
		}
		out = append(out, device{
			MAC:            meta.MAC,
			Name:           meta.Name,
			Present:        meta.Status == "online",
			LastConnection: connector.ParseTime(meta.LastConnection),
			Raw:            raw,
		})
	}
	return out, nil
}

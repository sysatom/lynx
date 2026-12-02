package wakapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type summary struct {
	Date         string
	TotalSeconds float64
	Digital      string
	Raw          json.RawMessage
}

type summariesResponse struct {
	Data []json.RawMessage `json:"data"`
}

type summaryData struct {
	GrandTotal struct {
		TotalSeconds float64 `json:"total_seconds"`
		Digital      string  `json:"digital"`
		Text         string  `json:"text"`
	} `json:"grand_total"`
	Range struct {
		Date string `json:"date"`
	} `json:"range"`
}

type client struct {
	rc     *resty.Client
	apiKey string
}

func newClient(endpoint, apiKey string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), apiKey: apiKey}
}

// fetchSummary returns the WakaTime-compatible daily summary for one
// day (YYYY-MM-DD). Days without heartbeats yield a zero summary.
func (c *client) fetchSummary(ctx context.Context, day string) (summary, error) {
	auth := base64.StdEncoding.EncodeToString([]byte(c.apiKey))
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Basic "+auth).
		SetQueryParams(map[string]string{"start": day, "end": day}).
		Get("/api/compat/wakatime/v1/users/current/summaries")
	if err != nil {
		return summary{}, fmt.Errorf("wakapi summaries: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return summary{}, err
	}
	var decoded summariesResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return summary{}, fmt.Errorf("wakapi summaries decode: %w", err)
	}
	if len(decoded.Data) == 0 {
		return summary{Date: day}, nil
	}
	// The payload kept for the event is the vendor's raw day record,
	// including its categories/projects/languages breakdown.
	raw := decoded.Data[0]
	var first summaryData
	if err := sonic.Unmarshal(raw, &first); err != nil {
		return summary{}, fmt.Errorf("wakapi summary decode: %w", err)
	}
	date := first.Range.Date
	if date == "" {
		date = day
	}
	return summary{
		Date:         date,
		TotalSeconds: first.GrandTotal.TotalSeconds,
		Digital:      first.GrandTotal.Digital,
		Raw:          raw,
	}, nil
}

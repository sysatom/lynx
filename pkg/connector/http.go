package connector

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/httpx"
	"resty.dev/v3"
)

// HTTPError is a non-2xx vendor API response. It carries no response
// body: a vendor error body could echo credentials, and this error is
// logged and stored.
type HTTPError struct {
	Status int
}

// Error returns the response status.
func (e *HTTPError) Error() string {
	return fmt.Sprintf("vendor http status %d", e.Status)
}

// NewHTTPClient builds the shared thin HTTP client for connectors.
// Auth headers and session handling stay with each vendor client;
// retries stay with Runner backoff, so the client itself does not retry.
func NewHTTPClient(baseURL string) *resty.Client {
	return httpx.Resty(15*time.Second, 0).
		SetBaseURL(strings.TrimRight(baseURL, "/")).
		SetHeader("Accept", "application/json").
		SetHeader("User-Agent", "Lynx-Connector/1.0")
}

// CheckResponse converts a non-2xx response into an HTTPError.
func CheckResponse(resp *resty.Response) error {
	if resp == nil {
		return errors.New("vendor http: no response")
	}
	if resp.StatusCode() < 300 {
		return nil
	}
	return &HTTPError{Status: resp.StatusCode()}
}

// Package httpx provides a shared HTTP transport and body-capped readers
// for connectors, notify delivery, and pipeline http_request actions.
package httpx

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"resty.dev/v3"
)

const (
	// DefaultMaxBody is the default cap on inbound HTTP response bodies (2 MiB).
	DefaultMaxBody = 2 << 20
	defaultDial    = 5 * time.Second
	defaultTLS     = 5 * time.Second
	defaultHeader  = 10 * time.Second
)

var (
	transportOnce sync.Once
	transport     *http.Transport
)

// Transport returns the process-wide HTTP transport with connection
// pooling and strict dial/TLS/header timeouts. Callers should not Close
// it; it is shared.
func Transport() *http.Transport {
	transportOnce.Do(func() {
		transport = &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   defaultDial,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   10,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   defaultTLS,
			ResponseHeaderTimeout: defaultHeader,
			ExpectContinueTimeout: 1 * time.Second,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		}
	})
	return transport
}

// Client returns an *http.Client that uses the shared Transport.
// timeout is the overall request deadline; 0 means 15s.
func Client(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &http.Client{Transport: Transport(), Timeout: timeout}
}

// Resty returns a resty client on the shared Transport, with a total
// timeout and a response body cap. maxBody <= 0 uses DefaultMaxBody.
func Resty(timeout time.Duration, maxBody int64) *resty.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if maxBody <= 0 {
		maxBody = DefaultMaxBody
	}
	return resty.New().
		SetTransport(Transport()).
		SetTimeout(timeout).
		SetResponseBodyLimit(maxBody).
		SetHeader("User-Agent", "Lynx/1.0").
		// Homelab connectors authenticate over LAN HTTP on purpose.
		// Resty otherwise logs a warning on every such request.
		SetLoggerWarnLevel(true)
}

// ReadLimited reads up to max bytes from r and discards the rest.
// max <= 0 uses DefaultMaxBody.
func ReadLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBody
	}
	return io.ReadAll(io.LimitReader(r, maxBytes))
}

// DrainAndClose drains up to max bytes of resp.Body and closes it.
func DrainAndClose(resp *http.Response, maxBytes int64) {
	if resp == nil || resp.Body == nil {
		return
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBody
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes))
	_ = resp.Body.Close()
}

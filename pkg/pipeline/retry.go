package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultRetryAttempts is the total tries (including the first) when
// retry is enabled and the operator has not set a value.
const DefaultRetryAttempts = 3

// DefaultRetryInterval is the sleep between transient attempts.
const DefaultRetryInterval = time.Second

// MaxRetryAttempts caps per-pipeline and global retry attempts.
const MaxRetryAttempts = 5

// RetryConfig is the effective backoff policy for one pipeline run.
type RetryConfig struct {
	Enabled  bool
	Attempts int
	Interval time.Duration
}

// RetryOverride is an optional per-pipeline override stored on the
// definition. A nil Enabled keeps the global default.
type RetryOverride struct {
	Enabled  *bool `json:"enabled,omitempty"`
	Attempts int   `json:"attempts,omitempty"`
}

// Normalize returns a safe policy: attempts in [1, MaxRetryAttempts],
// interval at least 200ms and at most 15s.
func (c RetryConfig) Normalize() RetryConfig {
	if c.Attempts <= 0 {
		c.Attempts = DefaultRetryAttempts
	}
	if c.Attempts > MaxRetryAttempts {
		c.Attempts = MaxRetryAttempts
	}
	if c.Interval <= 0 {
		c.Interval = DefaultRetryInterval
	}
	if c.Interval < 200*time.Millisecond {
		c.Interval = 200 * time.Millisecond
	}
	if c.Interval > 15*time.Second {
		c.Interval = 15 * time.Second
	}
	return c
}

// ResolveRetry merges a per-pipeline override onto the global default.
func ResolveRetry(global RetryConfig, override *RetryOverride) RetryConfig {
	out := global.Normalize()
	if override == nil {
		return out
	}
	if override.Enabled != nil {
		out.Enabled = *override.Enabled
	}
	if override.Attempts > 0 {
		out.Attempts = override.Attempts
	}
	return out.Normalize()
}

var statusCodeRe = regexp.MustCompile(`(?i)status (\d{3})\b`)

// HTTPStatusOf extracts an HTTP status from err, or 0 if none is present.
func HTTPStatusOf(err error) int {
	if err == nil {
		return 0
	}
	if se, ok := errors.AsType[*StatusError](err); ok {
		return se.Status
	}
	m := statusCodeRe.FindStringSubmatch(err.Error())
	if len(m) != 2 {
		return 0
	}
	n, convErr := strconv.Atoi(m[1])
	if convErr != nil {
		return 0
	}
	return n
}

// StatusError is an HTTP status failure from http_request or an
// external notify delivery.
type StatusError struct {
	Status int
	Msg    string
}

func (e *StatusError) Error() string {
	if e == nil {
		return ""
	}
	if e.Msg != "" {
		return e.Msg
	}
	return fmt.Sprintf("status %d", e.Status)
}

// IsTransientStepError reports whether a pipeline step failure should
// be retried. Transient: timeouts, connection refused/reset, HTTP 429
// and 5xx. Permanent: 4xx except 429 (including 401/403/404), context
// cancellation, and configuration / policy / missing-channel errors.
func IsTransientStepError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	status := HTTPStatusOf(err)
	if status > 0 {
		return status == 429 || status >= 500
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "channel not found") || strings.Contains(msg, "channel disabled") {
		return false
	}
	if strings.Contains(msg, "unknown action") || strings.Contains(msg, "private") {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	for _, needle := range []string{
		"connection refused",
		"connection reset",
		"i/o timeout",
		"timeout",
		"deadline exceeded",
		"temporary failure",
		"tls handshake timeout",
		"broken pipe",
		"no such host", // DNS blip; rare but short-lived on a LAN
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func (r *Runner) retryPolicy(def Definition) RetryConfig {
	global := RetryConfig{}
	if r != nil {
		global = r.retry
	}
	return ResolveRetry(global, def.Retry)
}

func (r *Runner) withStepRetry(ctx context.Context, def Definition, run func() error) error {
	policy := r.retryPolicy(def)
	err := run()
	if err == nil || !policy.Enabled || !IsTransientStepError(err) {
		return err
	}
	attempts := policy.Attempts
	for i := 2; i <= attempts; i++ {
		if ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(policy.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
		next := run()
		if next == nil {
			return nil
		}
		err = next
		if !IsTransientStepError(err) {
			return err
		}
	}
	return err
}

package exporter

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/sysatom/lynx/pkg/httpx"
)

// ExecFunc runs a command and returns stdout. Tests inject a fake.
type ExecFunc func(ctx context.Context, name string, args ...string) (string, error)

// DefaultExec runs name with a timeout and caps stdout/stderr at 2 MiB.
func DefaultExec(timeout time.Duration) ExecFunc {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	maxBytes := int64(httpx.DefaultMaxBody)
	return func(ctx context.Context, name string, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &limitedWriter{buf: &stdout, max: maxBytes}
		cmd.Stderr = &limitedWriter{buf: &stderr, max: maxBytes}
		err := cmd.Run()
		out := stdout.String()
		if err != nil {
			msg := strings.TrimSpace(stderr.String())
			if len(msg) > 512 {
				msg = msg[:512]
			}
			if msg != "" {
				return out, fmt.Errorf("%s: %w: %s", name, err, msg)
			}
			return out, fmt.Errorf("%s: %w", name, err)
		}
		return out, nil
	}
}

type limitedWriter struct {
	buf *bytes.Buffer
	max int64
	n   int64
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.n >= w.max {
		return len(p), nil
	}
	remain := w.max - w.n
	if int64(len(p)) > remain {
		_, _ = w.buf.Write(p[:remain])
		w.n = w.max
		return len(p), nil
	}
	n, err := w.buf.Write(p)
	w.n += int64(n)
	return n, err
}

var _ io.Writer = (*limitedWriter)(nil)

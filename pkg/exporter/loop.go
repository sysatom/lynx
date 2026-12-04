package exporter

import (
	"context"
	"time"

	"github.com/sysatom/lynx/pkg/flog"
)

// HeartbeatEvery is the process-liveness cadence used by bundled exporters.
const HeartbeatEvery = 30 * time.Second

// RunHeartbeat posts process liveness immediately, then every
// HeartbeatEvery, until ctx is cancelled.
func RunHeartbeat(ctx context.Context, cli *Client, source string) {
	if cli == nil {
		return
	}
	send := func() {
		if err := cli.Heartbeat(ctx, source); err != nil {
			if ctx.Err() != nil {
				return
			}
			flog.ErrFields(err, "exporter heartbeat", map[string]any{"source": source})
			return
		}
		flog.DebugFields("exporter heartbeat ok", map[string]any{"source": source})
	}
	send()
	t := time.NewTicker(HeartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			send()
		}
	}
}

// RunPoll heartbeats source, runs poll immediately, then on interval
// until ctx is cancelled. Poll errors are logged and do not stop the loop.
func RunPoll(ctx context.Context, cli *Client, source string, interval time.Duration, poll func(context.Context) error) error {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	go RunHeartbeat(ctx, cli, source)
	if err := poll(ctx); err != nil && ctx.Err() == nil {
		flog.ErrFields(err, "exporter poll", map[string]any{"source": source})
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			if err := poll(ctx); err != nil && ctx.Err() == nil {
				flog.ErrFields(err, "exporter poll", map[string]any{"source": source})
			}
		}
	}
}

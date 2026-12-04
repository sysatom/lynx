package connector

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/sysatom/lynx/pkg/flog"
)

// maxBackoff caps the failure backoff delay between polls.
const maxBackoff = 30 * time.Minute

// Runner schedules every connector on its own goroutine and interval.
type Runner struct {
	store       StateStore
	writer      EventWriter
	connectors  []Connector
	pollTimeout time.Duration
}

// NewRunner constructs a Runner over the given connectors.
func NewRunner(store StateStore, writer EventWriter, connectors ...Connector) *Runner {
	return &Runner{store: store, writer: writer, connectors: connectors, pollTimeout: time.Minute}
}

// Run polls until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, c := range r.connectors {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.runLoop(ctx, c)
		}()
	}
	wg.Wait()
}

func (r *Runner) runLoop(ctx context.Context, c Connector) {
	failures := 0
	if err := sleepCtx(ctx, firstPollJitter(c.Interval())); err != nil {
		return
	}
	for {
		if err := r.PollConnector(ctx, c); err != nil {
			if ctx.Err() != nil {
				return
			}
			failures++
			log := flog.Module("connector." + c.Name())
			if failures == 1 || failures%5 == 0 {
				log.Error().Err(err).Int("failures", failures).Msg("poll failed")
			} else {
				log.Debug().Err(err).Int("failures", failures).Msg("poll failed")
			}
		} else {
			failures = 0
		}
		timer := time.NewTimer(withIntervalJitter(backoffDelay(c.Interval(), failures)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// firstPollJitter spreads the first poll of each connector across
// 0..min(interval, 30s) so many tickers do not wake together at startup.
func firstPollJitter(interval time.Duration) time.Duration {
	capd := 30 * time.Second
	if interval > 0 && interval < capd {
		capd = interval
	}
	if capd <= 0 {
		return 0
	}
	n, err := randInt63n(int64(capd) + 1)
	if err != nil {
		return 0
	}
	return time.Duration(n)
}

// withIntervalJitter applies +/- 10% jitter to a poll delay.
func withIntervalJitter(d time.Duration) time.Duration {
	if d <= 0 {
		return d
	}
	delta := d / 10
	if delta <= 0 {
		return d
	}
	n, err := randInt63n(int64(2*delta) + 1)
	if err != nil {
		return d
	}
	return d - delta + time.Duration(n)
}

// randInt63n returns a uniform value in [0, n) from crypto/rand.
func randInt63n(n int64) (int64, error) {
	if n <= 0 {
		return 0, nil
	}
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		return 0, err
	}
	return v.Int64(), nil
}

func backoffDelay(interval time.Duration, failures int) time.Duration {
	d := interval
	for range failures {
		if d >= maxBackoff {
			return maxBackoff
		}
		d *= 2
	}
	if d > maxBackoff {
		return maxBackoff
	}
	return d
}

// PollAll polls every connector once, in registration order.
func (r *Runner) PollAll(ctx context.Context) error {
	var errs []error
	for _, c := range r.connectors {
		if err := r.PollConnector(ctx, c); err != nil {
			errs = append(errs, fmt.Errorf("connector %s: %w", c.Name(), err))
		}
	}
	return errors.Join(errs...)
}

// PollConnector runs one poll cycle for one connector: fetch with the
// saved cursor, write the items, and only then advance the cursor. A
// failed fetch or write records the failure and leaves the cursor
// untouched, so the next poll retries the same window and ingest
// idempotency absorbs any duplicates.
func (r *Runner) PollConnector(ctx context.Context, c Connector) error {
	state, err := r.store.LoadConnectorState(ctx, c.Name())
	if err != nil {
		return r.recordFailure(ctx, c.Name(), fmt.Errorf("load connector state: %w", err))
	}
	pollCtx, cancel := context.WithTimeout(ctx, r.pollTimeout)
	result, err := c.Poll(pollCtx, state.Cursor)
	cancel()
	if err != nil {
		return r.recordFailure(ctx, c.Name(), err)
	}
	if len(result.Items) > 0 {
		if r.writer == nil {
			return r.recordFailure(ctx, c.Name(), errors.New("connector runner has no event writer"))
		}
		if _, err := r.writer.WriteRawEventBatch(ctx, result.Items); err != nil {
			return r.recordFailure(ctx, c.Name(), fmt.Errorf("write raw events: %w", err))
		}
	}
	next := result.NextCursor
	if next == nil {
		next = state.Cursor
	}
	if err := r.store.SaveConnectorCursor(ctx, c.Name(), next, time.Now().UTC()); err != nil {
		return r.recordFailure(ctx, c.Name(), fmt.Errorf("save connector cursor: %w", err))
	}
	return nil
}

func (r *Runner) recordFailure(ctx context.Context, name string, err error) error {
	err = sanitizeError(err)
	if rerr := r.store.RecordConnectorFailure(ctx, name, err.Error(), time.Now().UTC()); rerr != nil {
		return fmt.Errorf("%w (record failure: %v)", err, rerr)
	}
	return err
}

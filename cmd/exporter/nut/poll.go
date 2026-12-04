package main

import (
	"context"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
	"github.com/sysatom/lynx/pkg/flog"
)

const nutSource = "nut"

// Poller watches NUT UPS names via upsc.
type Poller struct {
	Exec         exporter.ExecFunc
	Client       *exporter.Client
	Bin          string
	Names        []string
	Host         string
	RuntimeLow   int
	Reminder     time.Duration
	now          func() time.Time
	seen         map[string]upsSnapshot
	lastReminder map[string]time.Time
}

func (p *Poller) Poll(ctx context.Context) error {
	if p.seen == nil {
		p.seen = map[string]upsSnapshot{}
		p.lastReminder = map[string]time.Time{}
	}
	if p.now == nil {
		p.now = time.Now
	}
	bin := p.Bin
	if bin == "" {
		bin = "upsc"
	}
	for _, name := range p.Names {
		out, err := p.Exec(ctx, bin, name)
		if err != nil {
			return fmt.Errorf("upsc %s: %w", name, err)
		}
		cur := parseUpsc(name, out)
		prev, hasPrev := p.seen[name]
		now := p.now()
		events, reminderAt := classifyUPS(hasPrev, prev, cur, p.RuntimeLow, p.Reminder, p.lastReminder[name], now)
		if !hasPrev {
			p.seen[name] = cur
			continue
		}
		for _, ev := range events {
			if err := p.ingest(ctx, ev, cur); err != nil {
				return err
			}
		}
		p.seen[name] = cur
		p.lastReminder[name] = reminderAt
	}
	return nil
}

func (p *Poller) ingest(ctx context.Context, ev upsEvent, cur upsSnapshot) error {
	title := ev.Title + " on " + p.Host
	body := map[string]any{
		"UPS":      cur.Name,
		"Hostname": p.Host,
		"Status":   cur.Status,
		"Charge":   cur.Charge,
		"Runtime":  cur.Runtime,
		"Load":     cur.Load,
	}
	payload, err := sonic.Marshal(body)
	if err != nil {
		return fmt.Errorf("payload marshal: %w", err)
	}
	ext := p.Host + ":" + cur.Name + ":" + ev.Key
	results, err := p.Client.IngestKeyed(ctx, ext, event.IngestItem{
		Source:     nutSource,
		ExternalID: ext,
		Type:       ev.Type,
		Title:      title,
		Payload:    payload,
	})
	if err != nil {
		return err
	}
	fields := map[string]any{"ups": cur.Name, "type": ev.Type, "status": cur.Status, "host": p.Host}
	if len(results) > 0 {
		fields["created"] = results[0].Created
		fields["raw_event_id"] = results[0].RawEventID
	}
	flog.InfoFields("ingested nut event", fields)
	return nil
}

package main

import (
	"context"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
	"github.com/sysatom/lynx/pkg/flog"
)

const smartSource = "smart"

// Poller watches an explicit device list with smartctl.
type Poller struct {
	Exec      exporter.ExecFunc
	Client    *exporter.Client
	Bin       string
	Sudo      bool
	Devices   []string
	Host      string
	TempLimit int
	seen      map[string]diskSnapshot
}

func (p *Poller) Poll(ctx context.Context) error {
	if p.seen == nil {
		p.seen = map[string]diskSnapshot{}
	}
	for _, dev := range p.Devices {
		out, err := p.runSmartctl(ctx, dev)
		if err != nil {
			return fmt.Errorf("smartctl %s: %w", dev, err)
		}
		cur, err := parseSmartctlJSON(dev, out)
		if err != nil {
			return fmt.Errorf("smartctl %s: parse json: %w", dev, err)
		}
		prev, hasPrev := p.seen[dev]
		events := classifyDisk(hasPrev, prev, cur, p.TempLimit)
		if !hasPrev {
			p.seen[dev] = cur
			continue
		}
		for _, ev := range events {
			if err := p.ingest(ctx, ev, cur); err != nil {
				return err
			}
		}
		p.seen[dev] = cur
	}
	return nil
}

func (p *Poller) runSmartctl(ctx context.Context, dev string) (string, error) {
	bin := p.Bin
	if bin == "" {
		bin = "smartctl"
	}
	args := []string{"--json=c", "-H", "-A", dev}
	if p.Sudo {
		return p.Exec(ctx, "sudo", append([]string{"-n", bin}, args...)...)
	}
	return p.Exec(ctx, bin, args...)
}

func (p *Poller) ingest(ctx context.Context, ev diskEvent, cur diskSnapshot) error {
	title := ev.Title + " on " + p.Host
	body := map[string]any{
		"Device":   cur.Device,
		"Hostname": p.Host,
	}
	if cur.Passed != nil {
		body["Passed"] = *cur.Passed
	}
	if cur.HasTemp {
		body["Temperature"] = cur.Temp
	}
	if ev.Attr != nil {
		body["AttributeID"] = ev.Attr.ID
		body["AttributeName"] = ev.Attr.Name
		body["WhenFailed"] = ev.Attr.WhenFailed
	}
	if cur.HasNVMe {
		body["NVMeCriticalWarning"] = cur.NVMeWarn
	}
	payload, err := sonic.Marshal(body)
	if err != nil {
		return fmt.Errorf("payload marshal: %w", err)
	}
	ext := p.Host + ":" + cur.Device + ":" + ev.Key
	results, err := p.Client.IngestKeyed(ctx, ext, event.IngestItem{
		Source:     smartSource,
		ExternalID: ext,
		Type:       ev.Type,
		Title:      title,
		Payload:    payload,
	})
	if err != nil {
		return err
	}
	fields := map[string]any{"device": cur.Device, "type": ev.Type, "host": p.Host}
	if len(results) > 0 {
		fields["created"] = results[0].Created
		fields["raw_event_id"] = results[0].RawEventID
	}
	flog.InfoFields("ingested smart event", fields)
	return nil
}

package main

import (
	"context"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
	"github.com/sysatom/lynx/pkg/flog"
)

const systemdSource = "systemd"

// Poller watches an explicit unit list.
type Poller struct {
	Exec   exporter.ExecFunc
	Client *exporter.Client
	Bin    string
	User   bool
	Units  []string
	Host   string
	seen   map[string]unitSnapshot
}

func (p *Poller) Poll(ctx context.Context) error {
	if p.seen == nil {
		p.seen = map[string]unitSnapshot{}
	}
	bin := p.Bin
	if bin == "" {
		bin = "systemctl"
	}
	args := []string{"show", "--property=Id,ActiveState,SubState,Result,Description,LoadState,NRestarts", "--no-pager"}
	if p.User {
		args = append([]string{"--user"}, args...)
	}
	args = append(args, p.Units...)
	out, err := p.Exec(ctx, bin, args...)
	if err != nil {
		return err
	}
	for _, cur := range parseSystemctlShow(out) {
		prev, hasPrev := p.seen[cur.ID]
		typ, remember := classifyUnit(hasPrev, prev, cur)
		if typ == "" {
			if remember {
				p.seen[cur.ID] = cur
			}
			continue
		}
		if err := p.ingest(ctx, typ, prev, cur); err != nil {
			return err
		}
		if remember {
			p.seen[cur.ID] = cur
		}
	}
	return nil
}

func (p *Poller) ingest(ctx context.Context, typ string, prev, cur unitSnapshot) error {
	host := p.Host
	title := unitTitle(typ, cur, host)
	body := map[string]any{
		"Unit":        cur.ID,
		"Hostname":    host,
		"ActiveState": cur.ActiveState,
		"SubState":    cur.SubState,
		"Result":      cur.Result,
		"Description": cur.Description,
		"LoadState":   cur.LoadState,
		"NRestarts":   cur.NRestarts,
	}
	if prev.ActiveState != "" {
		body["PreviousActiveState"] = prev.ActiveState
		body["PreviousSubState"] = prev.SubState
	}
	payload, err := sonic.Marshal(body)
	if err != nil {
		return fmt.Errorf("payload marshal: %w", err)
	}
	ext := unitExternalID(host, typ, cur)
	results, err := p.Client.IngestKeyed(ctx, ext, event.IngestItem{
		Source:     systemdSource,
		ExternalID: ext,
		Type:       typ,
		Title:      title,
		Payload:    payload,
	})
	if err != nil {
		return err
	}
	fields := map[string]any{
		"unit":   cur.ID,
		"type":   typ,
		"active": cur.ActiveState,
		"sub":    cur.SubState,
		"host":   host,
	}
	if len(results) > 0 {
		fields["created"] = results[0].Created
		fields["raw_event_id"] = results[0].RawEventID
	}
	flog.InfoFields("ingested systemd event", fields)
	return nil
}

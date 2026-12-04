// Command lynx-exporter-systemd ingests systemd unit status changes into Lynx.
//
// It is intended to run on a Linux homelab host with `systemctl` available.
// Configure an explicit unit list via LYNX_SYSTEMD_UNITS; there is no
// default that watches every unit on the system.
package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sysatom/lynx/pkg/exporter"
	"github.com/sysatom/lynx/pkg/flog"
	_ "go.uber.org/automaxprocs"
	"go.uber.org/fx"
)

func main() {
	flog.Init(flog.Config{Level: os.Getenv("LYNX_LOG_LEVEL")})
	app := fx.New(
		fx.WithLogger(flog.NewFxLogger),
		fx.Provide(newClient, newPoller),
		fx.Invoke(runExporter),
	)
	if err := app.Err(); err != nil {
		flog.Fatal("%v", err)
	}
	app.Run()
}

func newClient() (*exporter.Client, error) {
	token := os.Getenv("LYNX_TOKEN")
	if token == "" {
		return nil, errors.New("LYNX_TOKEN is required")
	}
	baseURL := exporter.Env("LYNX_URL", "http://127.0.0.1:6123")
	flog.InfoFields("lynx-exporter-systemd starting", map[string]any{
		"lynx_url": baseURL,
	})
	return exporter.NewClient(baseURL, token), nil
}

func newPoller(cli *exporter.Client) (*Poller, error) {
	units := exporter.EnvList("LYNX_SYSTEMD_UNITS")
	if len(units) == 0 {
		return nil, errors.New("LYNX_SYSTEMD_UNITS is required (comma-separated unit names, for example docker.service,caddy.service,postgresql.service)")
	}
	user := truthy(os.Getenv("LYNX_SYSTEMD_USER"))
	timeout := exporter.EnvDuration("LYNX_CMD_TIMEOUT", 10*time.Second)
	p := &Poller{
		Exec:   exporter.DefaultExec(timeout),
		Client: cli,
		Bin:    exporter.Env("LYNX_SYSTEMCTL_BIN", "systemctl"),
		User:   user,
		Units:  units,
		Host:   exporter.Hostname(),
	}
	flog.InfoFields("watching systemd units", map[string]any{
		"units":  strings.Join(units, ","),
		"user":   user,
		"host":   p.Host,
		"bin":    p.Bin,
		"period": exporter.EnvDuration("LYNX_SYSTEMD_INTERVAL", 30*time.Second).String(),
	})
	return p, nil
}

func runExporter(lc fx.Lifecycle, poller *Poller, cli *exporter.Client, shutdowner fx.Shutdowner) {
	ctx, cancel := context.WithCancel(context.Background())
	var stopping atomic.Bool
	interval := exporter.EnvDuration("LYNX_SYSTEMD_INTERVAL", 30*time.Second)
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				err := exporter.RunPoll(ctx, cli, systemdSource, interval, poller.Poll)
				if stopping.Load() {
					return
				}
				if err != nil {
					flog.Err(err)
					if err := shutdowner.Shutdown(fx.ExitCode(1)); err != nil {
						flog.ErrFields(err, "shutdown", nil)
					}
					return
				}
				if err := shutdowner.Shutdown(); err != nil {
					flog.ErrFields(err, "shutdown", nil)
				}
			}()
			return nil
		},
		OnStop: func(context.Context) error {
			flog.Info("lynx-exporter-systemd shutting down")
			stopping.Store(true)
			cancel()
			return nil
		},
	})
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

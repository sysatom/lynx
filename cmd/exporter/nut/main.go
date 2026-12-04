// Command lynx-exporter-nut ingests Network UPS Tools (upsc) status
// changes into Lynx. It is intended to run on a Linux homelab host
// with NUT installed. Configure UPS names with LYNX_NUT_UPS.
package main

import (
	"context"
	"errors"
	"os"
	"strconv"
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
	flog.InfoFields("lynx-exporter-nut starting", map[string]any{
		"lynx_url": baseURL,
	})
	return exporter.NewClient(baseURL, token), nil
}

func newPoller(cli *exporter.Client) (*Poller, error) {
	names := exporter.EnvList("LYNX_NUT_UPS")
	if len(names) == 0 {
		return nil, errors.New("LYNX_NUT_UPS is required (comma-separated UPS names, for example ups or ups@localhost)")
	}
	runtimeLow := 300
	if raw := strings.TrimSpace(os.Getenv("LYNX_NUT_RUNTIME_SECONDS")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return nil, errors.New("LYNX_NUT_RUNTIME_SECONDS must be a non-negative integer (0 disables)")
		}
		runtimeLow = n
	}
	timeout := exporter.EnvDuration("LYNX_CMD_TIMEOUT", 10*time.Second)
	p := &Poller{
		Exec:       exporter.DefaultExec(timeout),
		Client:     cli,
		Bin:        exporter.Env("LYNX_UPSC_BIN", "upsc"),
		Names:      names,
		Host:       exporter.Hostname(),
		RuntimeLow: runtimeLow,
		Reminder:   exporter.EnvDuration("LYNX_NUT_REMINDER", 15*time.Minute),
	}
	flog.InfoFields("watching nut UPS", map[string]any{
		"ups":      strings.Join(names, ","),
		"host":     p.Host,
		"runtime":  runtimeLow,
		"reminder": p.Reminder.String(),
		"period":   exporter.EnvDuration("LYNX_NUT_INTERVAL", 30*time.Second).String(),
	})
	return p, nil
}

func runExporter(lc fx.Lifecycle, poller *Poller, cli *exporter.Client, shutdowner fx.Shutdowner) {
	ctx, cancel := context.WithCancel(context.Background())
	var stopping atomic.Bool
	interval := exporter.EnvDuration("LYNX_NUT_INTERVAL", 30*time.Second)
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				err := exporter.RunPoll(ctx, cli, nutSource, interval, poller.Poll)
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
			flog.Info("lynx-exporter-nut shutting down")
			stopping.Store(true)
			cancel()
			return nil
		},
	})
}

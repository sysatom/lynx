// Command lynx-exporter-smart ingests SMART disk health into Lynx.
// It is intended to run on a Linux homelab host with smartctl
// (smartmontools). Configure devices with LYNX_SMART_DEVICES. Access
// often requires extra privileges; set LYNX_SMART_SUDO=1 to run
// `sudo -n smartctl` (non-interactive).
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
	flog.InfoFields("lynx-exporter-smart starting", map[string]any{
		"lynx_url": baseURL,
	})
	return exporter.NewClient(baseURL, token), nil
}

func newPoller(cli *exporter.Client) (*Poller, error) {
	devices := exporter.EnvList("LYNX_SMART_DEVICES")
	if len(devices) == 0 {
		return nil, errors.New("LYNX_SMART_DEVICES is required (comma-separated devices, for example /dev/sda,/dev/nvme0n1)")
	}
	tempLimit := 60
	if raw := strings.TrimSpace(os.Getenv("LYNX_SMART_TEMP_C")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return nil, errors.New("LYNX_SMART_TEMP_C must be a non-negative integer (0 disables)")
		}
		tempLimit = n
	}
	timeout := exporter.EnvDuration("LYNX_CMD_TIMEOUT", 15*time.Second)
	p := &Poller{
		Exec:      exporter.DefaultExec(timeout),
		Client:    cli,
		Bin:       exporter.Env("LYNX_SMARTCTL_BIN", "smartctl"),
		Sudo:      truthy(os.Getenv("LYNX_SMART_SUDO")),
		Devices:   devices,
		Host:      exporter.Hostname(),
		TempLimit: tempLimit,
	}
	flog.InfoFields("watching smart devices", map[string]any{
		"devices": strings.Join(devices, ","),
		"host":    p.Host,
		"temp_c":  tempLimit,
		"sudo":    p.Sudo,
		"period":  exporter.EnvDuration("LYNX_SMART_INTERVAL", 5*time.Minute).String(),
	})
	return p, nil
}

func runExporter(lc fx.Lifecycle, poller *Poller, cli *exporter.Client, shutdowner fx.Shutdowner) {
	ctx, cancel := context.WithCancel(context.Background())
	var stopping atomic.Bool
	interval := exporter.EnvDuration("LYNX_SMART_INTERVAL", 5*time.Minute)
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				err := exporter.RunPoll(ctx, cli, smartSource, interval, poller.Poll)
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
			flog.Info("lynx-exporter-smart shutting down")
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

// Command lynx-exporter-docker ingests Docker container events into Lynx.
//
// Prefers the Docker Engine events API (DOCKER_HOST or the platform default
// socket/npipe). Falls back to stdin JSON lines when LYNX_DOCKER_STDIN=1 or
// the API is unavailable (useful for tests and `docker events | …` pipes).
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/exporter"
	"github.com/sysatom/lynx/pkg/flog"
	_ "go.uber.org/automaxprocs"
	"go.uber.org/fx"
)

type dockerEvent struct {
	Status string `json:"status"`
	ID     string `json:"id"`
	From   string `json:"from"`
	Type   string `json:"Type"`
	Action string `json:"Action"`
	Actor  struct {
		ID         string            `json:"ID"`
		Attributes map[string]string `json:"Attributes"`
	} `json:"Actor"`
	Time     int64 `json:"time"`
	TimeNano int64 `json:"timeNano"`
}

func main() {
	flog.Init(flog.Config{Level: os.Getenv("LYNX_LOG_LEVEL")})
	app := fx.New(
		fx.WithLogger(flog.NewFxLogger),
		fx.Provide(newClient),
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
	return exporter.NewClient(env("LYNX_URL", "http://127.0.0.1:8080"), token), nil
}

func runExporter(lc fx.Lifecycle, cli *exporter.Client, shutdowner fx.Shutdowner) {
	ctx, cancel := context.WithCancel(context.Background())
	var stopping atomic.Bool
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				err := run(ctx, cli)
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
			stopping.Store(true)
			cancel()
			return nil
		},
	})
}

func run(ctx context.Context, cli *exporter.Client) error {
	if os.Getenv("LYNX_DOCKER_STDIN") == "1" {
		if err := runStdin(ctx, cli); err != nil {
			return fmt.Errorf("stdin: %w", err)
		}
		return nil
	}

	if err := streamDockerAPI(ctx, cli); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		flog.Warn("docker api unavailable (%v); falling back to stdin JSON lines", err)
		if err := runStdin(ctx, cli); err != nil {
			return fmt.Errorf("stdin: %w", err)
		}
	}
	return nil
}

func runStdin(ctx context.Context, cli *exporter.Client) error {
	flog.Info("lynx-exporter-docker reading docker events JSON from stdin")
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg dockerEvent
		if err := sonic.Unmarshal(line, &msg); err != nil {
			flog.ErrFields(err, "skip docker event", nil)
			continue
		}
		if err := ingestDocker(ctx, cli, msg); err != nil {
			flog.ErrFields(err, "ingest docker event", nil)
		}
	}
	return sc.Err()
}

func ingestDocker(ctx context.Context, cli *exporter.Client, msg dockerEvent) error {
	name := msg.Actor.Attributes["name"]
	action := msg.Action
	if action == "" {
		action = msg.Status
	}
	id := msg.Actor.ID
	if id == "" {
		id = msg.ID
	}
	payload, err := sonic.Marshal(map[string]any{
		"Action": action,
		"Name":   name,
		"ID":     id,
		"Type":   msg.Type,
	})
	if err != nil {
		return fmt.Errorf("payload marshal: %w", err)
	}
	ts := msg.TimeNano
	if ts == 0 {
		ts = msg.Time * int64(time.Second)
	}
	eventType, ok := dockerEventType(action)
	if !ok {
		// Actions outside the finite mapped set are not ingested.
		return nil
	}
	occurred := time.Unix(0, ts).UTC()
	ext := fmt.Sprintf("%s:%s:%d", id, action, ts)
	_, err = cli.Ingest(ctx, event.IngestItem{
		Source:     "docker",
		ExternalID: ext,
		Type:       eventType,
		Payload:    payload,
		OccurredAt: &occurred,
	})
	return err
}

// dockerEventType maps a Docker action to a three-segment event type
// with a past-tense final segment. Actions outside the finite mapped
// set report ok == false and are skipped by the caller.
func dockerEventType(action string) (string, bool) {
	switch strings.ToLower(action) {
	case "create":
		return "docker.container.created", true
	case "start":
		return "docker.container.started", true
	case "die":
		return "docker.container.died", true
	case "oom":
		return "docker.container.oom_killed", true
	default:
		return "", false
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

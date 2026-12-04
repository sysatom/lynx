package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/exporter"
	"github.com/sysatom/lynx/pkg/flog"
	"resty.dev/v3"
)

// streamDockerAPI connects to the Docker Engine events API and ingests each event.
// The resty client wraps a transport that dials the Engine socket/npipe.
func streamDockerAPI(ctx context.Context, cli *exporter.Client) error {
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		host = defaultDockerHost()
	}
	flog.DebugFields("connecting to Docker Engine", map[string]any{"host": host})
	httpCli, err := dockerHTTPClient(host)
	if err != nil {
		return err
	}
	// ResponseDoNotParse keeps the events stream readable line by line.
	rc := resty.NewWithClient(httpCli).SetResponseDoNotParse(true)
	if err := dockerPing(ctx, rc); err != nil {
		return err
	}
	flog.DebugFields("docker engine reachable", map[string]any{"host": host})
	return consumeDockerEvents(ctx, rc, cli, host)
}

func dockerHTTPClient(host string) (*http.Client, error) {
	network, addr, err := parseDockerHost(host)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialDocker(ctx, network, addr)
		},
	}
	return &http.Client{Transport: transport}, nil
}

func dockerPing(ctx context.Context, rc *resty.Client) error {
	resp, err := rc.R().SetContext(ctx).Get("http://docker/_ping")
	if err != nil {
		return fmt.Errorf("docker ping: %w", err)
	}
	// ResponseDoNotParse leaves the body to the caller: drain and close it
	// so the socket connection can be reused.
	_, copyErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	closeErr := resp.Body.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if resp.StatusCode() != http.StatusOK {
		return fmt.Errorf("docker ping: status %d", resp.StatusCode())
	}
	return nil
}

func consumeDockerEvents(ctx context.Context, rc *resty.Client, cli *exporter.Client, host string) error {
	filters, err := sonic.Marshal(map[string][]string{"type": {"container"}})
	if err != nil {
		return fmt.Errorf("filters marshal: %w", err)
	}
	eventsURL := "http://docker/events?filters=" + url.QueryEscape(string(filters))
	resp, err := rc.R().SetContext(ctx).Get(eventsURL)
	if err != nil {
		return fmt.Errorf("docker events: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode() != http.StatusOK {
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 512))
		if rerr != nil {
			return fmt.Errorf("docker events: status %d", resp.StatusCode())
		}
		return fmt.Errorf("docker events: status %d: %s", resp.StatusCode(), strings.TrimSpace(string(body)))
	}

	flog.InfoFields("lynx-exporter-docker streaming Docker Engine events", map[string]any{
		"host": host,
	})
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		select {
		case <-ctx.Done():
			flog.Info("lynx-exporter-docker events stream stopped")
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
			flog.ErrFields(err, "ingest docker event", map[string]any{
				"action": msg.Action,
				"status": msg.Status,
				"id":     msg.Actor.ID,
			})
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			flog.Info("lynx-exporter-docker events stream stopped")
			return nil
		}
		return err
	}
	if ctx.Err() != nil {
		flog.Info("lynx-exporter-docker events stream stopped")
		return nil
	}
	flog.Warn("docker events stream ended")
	return nil
}

func parseDockerHost(host string) (network, addr string, err error) {
	if host == "" {
		return "", "", errors.New("empty DOCKER_HOST")
	}
	if after, ok := strings.CutPrefix(host, "unix://"); ok {
		return "unix", after, nil
	}
	if after, ok := strings.CutPrefix(host, "npipe://"); ok {
		path := after
		path = strings.ReplaceAll(path, "/", "\\")
		if !strings.HasPrefix(path, "\\\\") {
			path = "\\\\" + strings.TrimPrefix(path, "\\")
		}
		return "npipe", path, nil
	}
	u, err := url.Parse(host)
	if err != nil {
		return "", "", err
	}
	switch u.Scheme {
	case "tcp", "http", "https":
		addr = u.Host
		if addr == "" {
			return "", "", fmt.Errorf("missing host in %s", host)
		}
		return "tcp", addr, nil
	case "unix":
		return "unix", u.Path, nil
	case "npipe":
		return "npipe", u.Path, nil
	default:
		return "", "", fmt.Errorf("unsupported DOCKER_HOST scheme %q", u.Scheme)
	}
}

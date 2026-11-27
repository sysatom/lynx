package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/exporter"
)

// streamDockerAPI connects to the Docker Engine events API and ingests each event.
func streamDockerAPI(ctx context.Context, cli *exporter.Client) error {
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		host = defaultDockerHost()
	}
	httpCli, err := dockerHTTPClient(host)
	if err != nil {
		return err
	}
	if err := dockerPing(ctx, httpCli); err != nil {
		return err
	}
	return consumeDockerEvents(ctx, httpCli, cli, host)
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

func dockerPing(ctx context.Context, httpCli *http.Client) error {
	pingReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/_ping", http.NoBody)
	if err != nil {
		return err
	}
	pingResp, err := httpCli.Do(pingReq)
	if err != nil {
		return fmt.Errorf("docker ping: %w", err)
	}
	_, copyErr := io.Copy(io.Discard, pingResp.Body)
	closeErr := pingResp.Body.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if pingResp.StatusCode != http.StatusOK {
		return fmt.Errorf("docker ping: status %d", pingResp.StatusCode)
	}
	return nil
}

func consumeDockerEvents(ctx context.Context, httpCli *http.Client, cli *exporter.Client, host string) error {
	filters, err := sonic.Marshal(map[string][]string{"type": {"container"}})
	if err != nil {
		return fmt.Errorf("filters marshal: %w", err)
	}
	eventsURL := "http://docker/events?filters=" + url.QueryEscape(string(filters))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, eventsURL, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := httpCli.Do(req)
	if err != nil {
		return fmt.Errorf("docker events: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 512))
		if rerr != nil {
			return fmt.Errorf("docker events: status %d", resp.StatusCode)
		}
		return fmt.Errorf("docker events: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	log.Printf("lynx-exporter-docker streaming Docker Engine events from %s", host)
	sc := bufio.NewScanner(resp.Body)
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
			log.Printf("skip: %v", err)
			continue
		}
		if err := ingestDocker(ctx, cli, msg); err != nil {
			log.Printf("ingest: %v", err)
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	return nil
}

func parseDockerHost(host string) (network, addr string, err error) {
	if host == "" {
		return "", "", errors.New("empty DOCKER_HOST")
	}
	if strings.HasPrefix(host, "unix://") {
		return "unix", strings.TrimPrefix(host, "unix://"), nil
	}
	if strings.HasPrefix(host, "npipe://") {
		path := strings.TrimPrefix(host, "npipe://")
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

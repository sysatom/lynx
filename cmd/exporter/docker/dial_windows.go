//go:build windows

package main

import (
	"context"
	"net"
	"strings"

	"github.com/Microsoft/go-winio"
)

func defaultDockerHost() string {
	return "npipe:////./pipe/docker_engine"
}

func dialDocker(ctx context.Context, network, addr string) (net.Conn, error) {
	if network == "npipe" || strings.HasPrefix(addr, `\\.\pipe\`) {
		return winio.DialPipeContext(ctx, addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

//go:build !windows

package main

import (
	"context"
	"net"
)

func defaultDockerHost() string {
	return "unix:///var/run/docker.sock"
}

func dialDocker(ctx context.Context, network, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, addr)
}

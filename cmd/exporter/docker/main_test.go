package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDockerEventType_MapsFiniteActions_Behavior(t *testing.T) {
	cases := []struct {
		action string
		want   string
		ok     bool
	}{
		{action: "create", want: "docker.container.created", ok: true},
		{action: "start", want: "docker.container.started", ok: true},
		{action: "die", want: "docker.container.died", ok: true},
		{action: "oom", want: "docker.container.oom_killed", ok: true},
		{action: "START", want: "docker.container.started", ok: true},
		{action: "restart", want: "", ok: false},
		{action: "pause", want: "", ok: false},
		{action: "", want: "", ok: false},
	}
	for _, tc := range cases {
		got, ok := dockerEventType(tc.action)
		require.Equal(t, tc.ok, ok, "action %q", tc.action)
		require.Equal(t, tc.want, got, "action %q", tc.action)
	}
}

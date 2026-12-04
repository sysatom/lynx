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

func TestDockerPayload_PromotesImageExitAndKeepsAttributes_Behavior(t *testing.T) {
	msg := dockerEvent{
		From:   "hello-world:latest",
		Type:   "container",
		Scope:  "local",
		Action: "die",
	}
	msg.Actor.ID = "abc123"
	msg.Actor.Attributes = map[string]string{
		"name":                           "lynx-payload-probe",
		"image":                          "hello-world",
		"exitCode":                       "0",
		"execDuration":                   "1",
		"com.docker.compose.project":     "homelab",
		"com.docker.compose.service":     "api",
		"desktop.docker.io/ports.scheme": "v2",
	}

	got := dockerPayload(msg, "die", "lynx-payload-probe", "abc123")

	require.Equal(t, "die", got["Action"])
	require.Equal(t, "lynx-payload-probe", got["Name"])
	require.Equal(t, "abc123", got["ID"])
	require.Equal(t, "container", got["Type"])
	require.Equal(t, "hello-world", got["Image"])
	require.Equal(t, "hello-world:latest", got["From"])
	require.Equal(t, "local", got["Scope"])
	require.Equal(t, "0", got["ExitCode"])
	require.Equal(t, "1", got["ExecDuration"])
	require.NotContains(t, got, "Signal")

	attrs, ok := got["Attributes"].(map[string]string)
	require.True(t, ok)
	require.Equal(t, "homelab", attrs["com.docker.compose.project"])
	require.Equal(t, "api", attrs["com.docker.compose.service"])
}

func TestDockerPayload_FallsBackImageFromFrom_Behavior(t *testing.T) {
	msg := dockerEvent{From: "nginx:alpine"}
	got := dockerPayload(msg, "create", "web", "id1")
	require.Equal(t, "nginx:alpine", got["Image"])
	require.Equal(t, "container", got["Type"])
	attrs, ok := got["Attributes"].(map[string]string)
	require.True(t, ok)
	require.Empty(t, attrs)
}

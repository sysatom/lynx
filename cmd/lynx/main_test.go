package main

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/version"
)

func TestRootCmd_ReportsVersion(t *testing.T) {
	original := version.Version
	version.Version = "v9.9.9"
	defer func() { version.Version = original }()

	cmd := newRootCmd()
	cmd.SetArgs([]string{"--version"})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(io.Discard)

	require.NoError(t, cmd.Execute())
	require.Contains(t, buf.String(), "v9.9.9")
}

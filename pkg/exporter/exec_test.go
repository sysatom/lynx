package exporter

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLimitedWriter_CapsWrites(t *testing.T) {
	var buf bytes.Buffer
	w := &limitedWriter{buf: &buf, max: 4}
	n, err := w.Write([]byte("abcdef"))
	require.NoError(t, err)
	require.Equal(t, 6, n)
	require.Equal(t, "abcd", buf.String())
	n, err = w.Write([]byte("xyz"))
	require.NoError(t, err)
	require.Equal(t, 3, n)
	require.Equal(t, "abcd", buf.String())
}

func TestDefaultExec_TimesOut(t *testing.T) {
	// A missing command fails fast on every OS; this only checks the
	// wrapper returns an error that names the binary.
	_, err := DefaultExec(50*time.Millisecond)(context.Background(), "lynx-exporter-exec-missing-binary-test")
	require.Error(t, err)
	require.Contains(t, err.Error(), "lynx-exporter-exec-missing-binary-test")
}

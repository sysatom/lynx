package flog

import (
	"errors"
	"io"
	"os"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

func TestInit_LoggerAndLevels_Behavior(t *testing.T) {
	Init(Config{Level: "debug", ModuleLevel: map[string]string{"outbox": "error"}})
	require.True(t, Initialized())
	require.Equal(t, zerolog.DebugLevel, GetLogger().GetLevel())
	require.Equal(t, zerolog.ErrorLevel, Module("outbox").GetLevel())
	require.NotNil(t, Sampled())
}

func TestModule_LogOutputNamesModule_Behavior(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	Init(Config{Level: "info", JSONOutput: true, ModuleLevel: map[string]string{"connector.transmission": "error"}})
	Module("connector.memos").Error().Err(errors.New("vendor http status 401")).Msg("poll failed")
	Module("connector.transmission").Error().Err(errors.New("dial timeout")).Msg("poll failed")
	Module("connector.transmission").Info().Msg("below module level")

	require.NoError(t, w.Close())
	os.Stdout = old
	out, err := io.ReadAll(r)
	require.NoError(t, err)
	require.Contains(t, string(out), `"module":"connector.memos"`)
	require.Contains(t, string(out), `"module":"connector.transmission"`)
	require.Contains(t, string(out), `"error":"vendor http status 401"`)
	require.NotContains(t, string(out), "below module level")
}

func TestErr_RecentErrors_Behavior(t *testing.T) {
	Init(Config{Level: "info"})
	before := len(RecentErrors())
	Err(errors.New("boom-one"))
	ErrFields(errors.New("boom-two"), "context", map[string]any{"k": "v"})
	recent := RecentErrors()
	require.Len(t, recent, before+2)
	require.Equal(t, "boom-one", recent[before].Message)
	require.Equal(t, "boom-two", recent[before+1].Message)
	require.NotEmpty(t, recent[before].Caller)
}

func TestFromConfig_Mapping_Behavior(t *testing.T) {
	fc := FromConfig(config.LogConfig{
		Level:    "debug",
		Sampling: &config.LogSampling{Burst: 5, Period: 2},
		Rotation: &config.LogRotation{MaxSize: 10, Compress: true},
	})
	require.Equal(t, "debug", fc.Level)
	require.NotNil(t, fc.Sampling)
	require.Equal(t, 5, fc.Sampling.Burst)
	require.NotNil(t, fc.Rotation)
	require.True(t, fc.Rotation.Compress)
}

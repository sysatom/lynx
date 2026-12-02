package flog

import (
	"errors"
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

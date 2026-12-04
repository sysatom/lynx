package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/config"
)

func TestFlogOptions_Mapping_Behavior(t *testing.T) {
	t.Parallel()
	fc := FlogOptions(config.LogConfig{
		Level:    "debug",
		Sampling: &config.LogSampling{Burst: 5, Period: 2},
		Rotation: &config.LogRotation{MaxSize: 10, Compress: true},
	})
	require.Equal(t, "debug", fc.Level)
	require.NotNil(t, fc.Sampling)
	require.Equal(t, 5, fc.Sampling.Burst)
	require.Equal(t, 2*time.Second, fc.Sampling.Period)
	require.NotNil(t, fc.Rotation)
	require.True(t, fc.Rotation.Compress)
}

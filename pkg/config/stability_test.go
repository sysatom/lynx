package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNormalize_StreamMaxLenZeroDefaultsAndNegativeDisables(t *testing.T) {
	zero := Config{}.normalize()
	require.Equal(t, 100000, zero.Retention.StreamMaxLen)
	disabled := Config{Retention: RetentionConfig{StreamMaxLen: -1}}.normalize()
	require.Equal(t, 0, disabled.Retention.StreamMaxLen)
	custom := Config{Retention: RetentionConfig{StreamMaxLen: 50000}}.normalize()
	require.Equal(t, 50000, custom.Retention.StreamMaxLen)
}

func TestNormalize_PoolAndPipelineGuards(t *testing.T) {
	cfg := Config{}.normalize()
	require.Equal(t, 25, cfg.Postgres.MaxOpenConns)
	require.Equal(t, 10, cfg.Postgres.MaxIdleConns)
	require.Equal(t, "30m", cfg.Postgres.ConnMaxLifetime)
	require.Equal(t, 30*time.Minute, cfg.Postgres.ConnMaxLifetimeDuration())
	require.Equal(t, 2, cfg.Pipelines.Workers)
	require.Equal(t, 5, cfg.Pipelines.MaxDeliveries)
	require.Equal(t, 30*time.Second, cfg.Pipelines.RunTimeoutDuration())
	require.Equal(t, 60*time.Second, cfg.Pipelines.ClaimIdleDuration())
	require.Equal(t, 20*time.Second, cfg.Pipelines.ShutdownTimeoutDuration())
	require.Equal(t, 60, cfg.Retention.RawEventDays)
	require.Equal(t, 60, cfg.Retention.PipelineRunDays)
	require.Equal(t, 7, cfg.Retention.OutboxDays)
	require.Equal(t, 1000, cfg.Retention.CleanupBatch)
	require.Equal(t, 50*time.Millisecond, cfg.Retention.CleanupSleepDuration())
	require.Equal(t, int64(2<<20), cfg.Action.HTTPMaxBodyOrDefault())

	capped := Config{Pipelines: PipelinesConfig{Workers: 99}}.normalize()
	require.Equal(t, 16, capped.Pipelines.Workers)
}

func TestDefault_StabilityKeys(t *testing.T) {
	cfg := Default()
	require.Equal(t, 100000, cfg.Retention.StreamMaxLen)
	require.Equal(t, 25, cfg.Postgres.MaxOpenConns)
	require.Equal(t, 2, cfg.Pipelines.Workers)
	require.Empty(t, cfg.Pprof.Listen)
}

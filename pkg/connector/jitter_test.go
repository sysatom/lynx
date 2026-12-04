package connector

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFirstPollJitter_BoundedByIntervalAndThirtySeconds(t *testing.T) {
	for range 50 {
		d := firstPollJitter(10 * time.Second)
		require.GreaterOrEqual(t, d, time.Duration(0))
		require.LessOrEqual(t, d, 10*time.Second)
	}
	for range 50 {
		d := firstPollJitter(5 * time.Minute)
		require.GreaterOrEqual(t, d, time.Duration(0))
		require.LessOrEqual(t, d, 30*time.Second)
	}
	for range 20 {
		d := firstPollJitter(0)
		require.GreaterOrEqual(t, d, time.Duration(0))
		require.LessOrEqual(t, d, 30*time.Second)
	}
}

func TestWithIntervalJitter_WithinTenPercent(t *testing.T) {
	base := time.Minute
	for range 50 {
		d := withIntervalJitter(base)
		require.GreaterOrEqual(t, d, base-base/10)
		require.LessOrEqual(t, d, base+base/10)
	}
	require.Equal(t, time.Duration(0), withIntervalJitter(0))
}

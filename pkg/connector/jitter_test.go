package connector

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFirstPollJitter_BoundedByIntervalAndThirtySeconds(t *testing.T) {
	for i := 0; i < 50; i++ {
		d := firstPollJitter(10 * time.Second)
		require.GreaterOrEqual(t, d, time.Duration(0))
		require.LessOrEqual(t, d, 10*time.Second)
	}
	for i := 0; i < 50; i++ {
		d := firstPollJitter(5 * time.Minute)
		require.GreaterOrEqual(t, d, time.Duration(0))
		require.LessOrEqual(t, d, 30*time.Second)
	}
	for i := 0; i < 20; i++ {
		d := firstPollJitter(0)
		require.GreaterOrEqual(t, d, time.Duration(0))
		require.LessOrEqual(t, d, 30*time.Second)
	}
}

func TestWithIntervalJitter_WithinTenPercent(t *testing.T) {
	base := time.Minute
	for i := 0; i < 50; i++ {
		d := withIntervalJitter(base)
		require.GreaterOrEqual(t, d, base-base/10)
		require.LessOrEqual(t, d, base+base/10)
	}
	require.Equal(t, time.Duration(0), withIntervalJitter(0))
}

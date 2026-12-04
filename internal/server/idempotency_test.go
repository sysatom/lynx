package server

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHashIdempotencyKeyIsStableAndDoesNotEmbedKey(t *testing.T) {
	sum := hashIdempotencyKey("replay-1")
	require.Equal(t, hashIdempotencyKey("replay-1"), sum)
	require.NotEqual(t, hashIdempotencyKey("replay-2"), sum)
	require.NotContains(t, sum, "replay-1")
	require.Len(t, sum, 64)
}

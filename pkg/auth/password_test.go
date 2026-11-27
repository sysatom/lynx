package auth

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHashPassword_RoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse")
	require.NoError(t, err)
	ok, err := VerifyPassword("correct horse", h)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = VerifyPassword("wrong", h)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestNewAPIToken_HashStable(t *testing.T) {
	plain, hash, err := NewAPIToken()
	require.NoError(t, err)
	require.Equal(t, hash, HashAPIToken(plain))
}

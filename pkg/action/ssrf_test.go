package action

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPPolicy_BlocksPrivateByDefault(t *testing.T) {
	p, err := NewHTTPPolicy(nil, nil)
	require.NoError(t, err)
	err = p.CheckURL("http://127.0.0.1/x")
	require.Error(t, err)
}

func TestHTTPPolicy_AllowsListedHost(t *testing.T) {
	p, err := NewHTTPPolicy(nil, []string{"example.com"})
	require.NoError(t, err)
	err = p.CheckURL("https://example.com/hook")
	require.NoError(t, err)
}

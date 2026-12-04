package redact

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPayload_MasksDefaultKeysAndNested(t *testing.T) {
	in := []byte(`{"Authorization":"Bearer secret","data":{"api_key":"abc","note":"ok","items":[{"password":"p","n":1}]}}`)
	out := Payload(in, Config{Enabled: true})
	require.JSONEq(t, `{"Authorization":"***","data":{"api_key":"***","note":"ok","items":[{"password":"***","n":1}]}}`, string(out))
	require.NotContains(t, string(out), "Bearer secret")
	require.NotContains(t, string(out), `"abc"`)
}

func TestPayload_DisabledAndNonJSONUnchanged(t *testing.T) {
	in := []byte(`{"password":"p"}`)
	require.Equal(t, in, Payload(in, Config{}))
	raw := []byte("not-json")
	require.Equal(t, raw, Payload(raw, Config{Enabled: true}))
}

func TestPayload_SuffixAndExtraAndPattern(t *testing.T) {
	in := []byte(`{"db_password":"x","custom":"y","ok":"z"}`)
	out := Payload(in, Config{
		Enabled:  true,
		Extra:    []string{"custom"},
		Patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)^ok$`)},
	})
	require.JSONEq(t, `{"db_password":"***","custom":"***","ok":"***"}`, string(out))
}

func TestPayload_DoesNotDropEvent(t *testing.T) {
	in := []byte(`{"title":"disk full","token":"t"}`)
	out := Payload(in, Config{Enabled: true})
	require.JSONEq(t, `{"title":"disk full","token":"***"}`, string(out))
}

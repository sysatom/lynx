package redact

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompilePatterns_SkipsEmptyAndInvalid(t *testing.T) {
	got := CompilePatterns([]string{"", "  ", "(", `(?i)^ok$`})
	require.Len(t, got, 1)
	require.True(t, got[0].MatchString("ok"))
}

func TestPayload_EmptyInputAndUnchangedObject(t *testing.T) {
	require.Nil(t, Payload(nil, Config{Enabled: true}))
	require.Equal(t, []byte{}, Payload([]byte{}, Config{Enabled: true}))
	in := []byte(`{"title":"ok"}`)
	out := Payload(in, Config{Enabled: true})
	require.Equal(t, in, out)
}

func TestPayload_TopLevelArrayAndAlreadyMasked(t *testing.T) {
	in := []byte(`[{"Cookie":"a=b"},{"ok":1}]`)
	out := Payload(in, Config{Enabled: true})
	require.JSONEq(t, `[{"Cookie":"***"},{"ok":1}]`, string(out))

	masked := []byte(`{"token":"***"}`)
	require.Equal(t, masked, Payload(masked, Config{Enabled: true}))
}

func TestPayload_SetCookieAndNilPattern(t *testing.T) {
	in := []byte(`{"Set-Cookie":"sid=1","n":1}`)
	out := Payload(in, Config{Enabled: true, Patterns: []*regexp.Regexp{nil}})
	require.JSONEq(t, `{"Set-Cookie":"***","n":1}`, string(out))
}

func TestPayload_DepthCapStopsRecursion(t *testing.T) {
	// Nest deeper than maxDepth so a secret at the bottom is left as-is.
	inner := `{"password":"deep"}`
	for range 20 {
		inner = `{"child":` + inner + `}`
	}
	out := Payload([]byte(inner), Config{Enabled: true})
	require.Contains(t, string(out), `"password":"deep"`)
}

func TestPayload_DefaultHeaderNames(t *testing.T) {
	in := []byte(`{"X-Api-Key":"k","Bearer":"t","ok":true}`)
	out := Payload(in, Config{Enabled: true})
	require.NotContains(t, string(out), `"k"`)
	require.NotContains(t, string(out), `"t"`)
	require.Contains(t, string(out), `"ok":true`)
}

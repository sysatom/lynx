package partials

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNotifyChannelSummary_HidesSecretsAndDescribesDestination(t *testing.T) {
	require.Equal(t, "In-app inbox", NotifyChannelSummary("inapp", nil))
	require.Equal(t, "https://example.com/hook", NotifyChannelSummary("webhook", []byte(`{"url":"https://example.com/hook"}`)))
	require.Equal(t, "ops @ https://ntfy.sh", NotifyChannelSummary("ntfy", []byte(`{"url":"https://ntfy.sh","topic":"ops"}`)))
	require.Equal(t, "ops@example.com via smtp.example.com:587", NotifyChannelSummary("email", []byte(`{"smtp":"smtp.example.com:587","to":"ops@example.com","password":"secret"}`)))
}

func TestRedactNotifyChannelConfig_StripsEmailPassword(t *testing.T) {
	out := RedactNotifyChannelConfig("email", []byte(`{"to":"ops@example.com","password":"secret"}`))
	require.NotContains(t, string(out), "secret")
	require.Contains(t, string(out), "ops@example.com")
	require.True(t, NotifyChannelHasPassword("email", []byte(`{"password":"secret"}`)))
	require.False(t, NotifyChannelHasPassword("email", []byte(`{"password":""}`)))
	require.False(t, NotifyChannelHasPassword("webhook", []byte(`{"url":"https://example.com"}`)))
}

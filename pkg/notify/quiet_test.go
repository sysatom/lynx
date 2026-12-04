package notify

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSettings_InQuietHours_CrossMidnight(t *testing.T) {
	s := Settings{
		QuietEnabled: true,
		QuietStart:   "22:00",
		QuietEnd:     "07:00",
		Timezone:     "Asia/Hong_Kong",
	}
	loc, err := time.LoadLocation("Asia/Hong_Kong")
	require.NoError(t, err)

	require.True(t, s.InQuietHours(time.Date(2026, 12, 4, 22, 30, 0, 0, loc)))
	require.True(t, s.InQuietHours(time.Date(2026, 12, 5, 1, 0, 0, 0, loc)))
	require.True(t, s.InQuietHours(time.Date(2026, 12, 5, 6, 59, 0, 0, loc)))
	require.False(t, s.InQuietHours(time.Date(2026, 12, 5, 7, 0, 0, 0, loc)))
	require.False(t, s.InQuietHours(time.Date(2026, 12, 4, 21, 59, 0, 0, loc)))
}

func TestSettings_InQuietHours_Disabled(t *testing.T) {
	s := DefaultSettings()
	require.False(t, s.QuietEnabled)
	require.False(t, s.InQuietHours(time.Now().UTC()))
}

func TestSettings_ValidateTimezone(t *testing.T) {
	s := DefaultSettings()
	s.Timezone = "Not/AZone"
	require.Error(t, s.Validate())
	s.Timezone = "UTC"
	require.NoError(t, s.Validate())
}

func TestDigestMessage_GroupsTitles(t *testing.T) {
	title, body := DigestMessage([]HeldItem{
		{Title: "Disk full"},
		{Title: "Disk full"},
		{Title: "Container died"},
	})
	require.Equal(t, "Lynx digest (3)", title)
	require.Contains(t, body, "[2] Disk full")
	require.Contains(t, body, "Container died")
}

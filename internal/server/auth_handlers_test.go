package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSetupVerification_FiveFailuresConsumeID(t *testing.T) {
	id := registerSetupVerification("user-1")
	t.Cleanup(func() { completeSetupVerification(id) })

	ent, ok := lookupSetupVerification(id)
	require.True(t, ok)
	require.Equal(t, "user-1", ent.UserID)

	for range setupVerificationMaxAttempts - 1 {
		require.True(t, failSetupVerification(id))
	}
	require.False(t, failSetupVerification(id))

	_, ok = lookupSetupVerification(id)
	require.False(t, ok)
}

func TestSetupVerification_CompletionConsumesID(t *testing.T) {
	id := registerSetupVerification("user-1")

	completeSetupVerification(id)

	_, ok := lookupSetupVerification(id)
	require.False(t, ok)
}

func TestSetupVerification_ExpiredIDIsRejected(t *testing.T) {
	id := registerSetupVerification("user-1")
	pendingMu.Lock()
	ent := pendingSetups[id]
	ent.ExpiresAt = time.Now().Add(-time.Minute)
	pendingSetups[id] = ent
	pendingMu.Unlock()

	_, ok := lookupSetupVerification(id)
	require.False(t, ok)
}

package specs

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAuth_SetupLoginTOTP_Behavior verifies the single-owner auth flow end
// to end: setup is one-shot, the setup TOTP verification ID accepts one
// correct code, password login mints a one-shot pending login, a correct
// TOTP (or an unused recovery code) exchanges it for a session, and logout
// with CSRF invalidates that session.
func TestAuth_SetupLoginTOTP_Behavior(t *testing.T) {
	e := requireBDD(t)

	// Setup already ran in TestMain; a second owner cannot be created.
	status, _ := e.do(t, nil, http.MethodPost, "/api/v1/setup", "", "",
		marshal(t, map[string]string{"password": "another-password-1"}))
	require.Equal(t, http.StatusConflict, status, "setup is one-shot")

	// The setup verification ID rejects a wrong code, accepts the correct
	// code exactly once, and is then consumed.
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/setup/verify-totp", "", "",
		marshal(t, map[string]string{"verification_id": e.verificationID, "code": wrongTOTP(t, e.totpSecret)}))
	require.Equal(t, http.StatusUnauthorized, status)
	status, body := e.do(t, nil, http.MethodPost, "/api/v1/setup/verify-totp", "", "",
		marshal(t, map[string]string{"verification_id": e.verificationID, "code": currentTOTP(t, e.totpSecret)}))
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/setup/verify-totp", "", "",
		marshal(t, map[string]string{"verification_id": e.verificationID, "code": currentTOTP(t, e.totpSecret)}))
	require.Equal(t, http.StatusUnauthorized, status, "verification ID is single-use")

	// Session-protected APIs reject anonymous callers.
	status, _ = e.do(t, nil, http.MethodGet, "/api/v1/events", "", "", nil)
	require.Equal(t, http.StatusUnauthorized, status)

	// A wrong password is rejected.
	status, _ = e.do(t, nil, http.MethodPost, "/api/v1/login", "", "",
		marshal(t, map[string]string{"password": "wrong-password"}))
	require.Equal(t, http.StatusUnauthorized, status)

	// A wrong TOTP code is rejected and consumes the pending login, so
	// even the correct code cannot reuse it afterwards.
	attempt := e.startLogin(t)
	status, _, err := e.tryCompleteLogin(attempt, wrongTOTP(t, e.totpSecret))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, status)
	status, _, err = e.tryCompleteLogin(attempt, currentTOTP(t, e.totpSecret))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, status, "pending login is one-shot")

	// A fresh password + TOTP login yields a working session.
	sess := e.login(t)
	status, _ = e.do(t, sess.client, http.MethodGet, "/api/v1/events", "", "", nil)
	require.Equal(t, http.StatusOK, status)

	// A recovery code signs in once; replaying the same code fails.
	require.NotEmpty(t, e.recoveryCodes, "setup issued recovery codes")
	recovery := e.recoveryCodes[0]
	e.completeLogin(t, e.startLogin(t), recovery)
	replayed := e.startLogin(t)
	status, _, err = e.tryCompleteLogin(replayed, recovery)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, status, "recovery codes are single-use")

	// Logout requires CSRF and invalidates the session.
	status, _ = e.do(t, sess.client, http.MethodPost, "/api/v1/logout", "", "", marshal(t, map[string]any{}))
	require.Equal(t, http.StatusForbidden, status, "logout without CSRF token is rejected")
	status, _ = e.do(t, sess.client, http.MethodPost, "/api/v1/logout", "", sess.csrf, marshal(t, map[string]any{}))
	require.Equal(t, http.StatusOK, status)
	status, _ = e.do(t, sess.client, http.MethodGet, "/api/v1/events", "", "", nil)
	require.Equal(t, http.StatusUnauthorized, status, "session no longer authenticates after logout")
}

//go:build integration

package specs

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The auth flow is stateful (one-shot setup verification, single-use
// recovery codes), so its steps run in order against the shared stack.
var _ = Describe("Auth: setup, login, and TOTP", Ordered, func() {
	It("enforces the single-owner auth flow end to end", func() {
		e := shared

		// Setup already ran in BeforeSuite; a second owner cannot be created.
		status, _ := e.do(nil, http.MethodPost, "/api/v1/setup", "", "",
			marshal(map[string]string{"password": "another-password-1"}))
		Expect(status).To(Equal(http.StatusConflict), "setup is one-shot")

		// The setup verification ID rejects a wrong code, accepts the correct
		// code exactly once, and is then consumed.
		status, _ = e.do(nil, http.MethodPost, "/api/v1/setup/verify-totp", "", "",
			marshal(map[string]string{"verification_id": e.verificationID, "code": wrongTOTP(e.totpSecret)}))
		Expect(status).To(Equal(http.StatusUnauthorized))
		status, body := e.do(nil, http.MethodPost, "/api/v1/setup/verify-totp", "", "",
			marshal(map[string]string{"verification_id": e.verificationID, "code": currentTOTP(e.totpSecret)}))
		Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
		status, _ = e.do(nil, http.MethodPost, "/api/v1/setup/verify-totp", "", "",
			marshal(map[string]string{"verification_id": e.verificationID, "code": currentTOTP(e.totpSecret)}))
		Expect(status).To(Equal(http.StatusUnauthorized), "verification ID is single-use")

		// Session-protected APIs reject anonymous callers.
		status, _ = e.do(nil, http.MethodGet, "/api/v1/events", "", "", nil)
		Expect(status).To(Equal(http.StatusUnauthorized))

		// A wrong password is rejected.
		status, _ = e.do(nil, http.MethodPost, "/api/v1/login", "", "",
			marshal(map[string]string{"password": "wrong-password"}))
		Expect(status).To(Equal(http.StatusUnauthorized))

		// A wrong TOTP code is rejected and consumes the pending login, so
		// even the correct code cannot reuse it afterwards.
		attempt := e.startLogin()
		status, _, err := e.tryCompleteLogin(attempt, wrongTOTP(e.totpSecret))
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(http.StatusUnauthorized))
		status, _, err = e.tryCompleteLogin(attempt, currentTOTP(e.totpSecret))
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(http.StatusUnauthorized), "pending login is one-shot")

		// A fresh password + TOTP login yields a working session.
		sess := e.login()
		status, _ = e.do(sess.client, http.MethodGet, "/api/v1/events", "", "", nil)
		Expect(status).To(Equal(http.StatusOK))

		// A recovery code signs in once; replaying the same code fails.
		Expect(e.recoveryCodes).NotTo(BeEmpty(), "setup issued recovery codes")
		recovery := e.recoveryCodes[0]
		e.completeLogin(e.startLogin(), recovery)
		replayed := e.startLogin()
		status, _, err = e.tryCompleteLogin(replayed, recovery)
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(http.StatusUnauthorized), "recovery codes are single-use")

		// Logout requires CSRF and invalidates the session.
		status, _ = e.do(sess.client, http.MethodPost, "/api/v1/logout", "", "", marshal(map[string]any{}))
		Expect(status).To(Equal(http.StatusForbidden), "logout without CSRF token is rejected")
		status, _ = e.do(sess.client, http.MethodPost, "/api/v1/logout", "", sess.csrf, marshal(map[string]any{}))
		Expect(status).To(Equal(http.StatusOK))
		status, _ = e.do(sess.client, http.MethodGet, "/api/v1/events", "", "", nil)
		Expect(status).To(Equal(http.StatusUnauthorized), "session no longer authenticates after logout")
	})
})

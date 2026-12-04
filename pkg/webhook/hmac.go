// Package webhook maps inbound HTTP webhooks onto RawEvent ingest items
// without changing the RawEvent domain model.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// SignatureHeaders are inspected for an HMAC of the request body.
var SignatureHeaders = []string{
	"X-Hub-Signature-256",
	"X-Gitea-Signature",
	"X-Forgejo-Signature",
	"X-Lynx-Signature",
}

// HasSignatureHeader reports whether any known signature header is set.
func HasSignatureHeader(getHeader func(string) string) bool {
	for _, name := range SignatureHeaders {
		if strings.TrimSpace(getHeader(name)) != "" {
			return true
		}
	}
	return false
}

// ValidHMAC reports whether the body matches the shared secret using any
// presented known signature header. A missing secret or empty header is
// not valid. The secret is never logged by this function.
func ValidHMAC(secret string, body []byte, getHeader func(string) string) bool {
	if strings.TrimSpace(secret) == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	sum := mac.Sum(nil)
	hexSum := hex.EncodeToString(sum)
	wantPrefixed := "sha256=" + hexSum
	ok := false
	for _, name := range SignatureHeaders {
		got := strings.TrimSpace(getHeader(name))
		if got == "" {
			continue
		}
		if hmac.Equal([]byte(normalizeSig(got)), []byte(hexSum)) || hmac.Equal([]byte(got), []byte(wantPrefixed)) {
			ok = true
			continue
		}
		// A presented signature that does not match is a hard failure,
		// even if another header would match.
		return false
	}
	return ok
}

func normalizeSig(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(strings.ToLower(v), "sha256=") {
		return v[7:]
	}
	return v
}

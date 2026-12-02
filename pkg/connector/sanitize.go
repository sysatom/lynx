package connector

import (
	"errors"
	"regexp"
)

var (
	bearerSecretPattern = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	namedSecretPattern  = regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|token|password|secret)\s*["']?\s*[:=]\s*["']?)[^&\s"',}]+`)
)

// sanitizeErrorText redacts credential-shaped fragments from an error
// message before it is logged or stored.
func sanitizeErrorText(s string) string {
	s = bearerSecretPattern.ReplaceAllString(s, "${1}[redacted]")
	return namedSecretPattern.ReplaceAllString(s, "${1}[redacted]")
}

func sanitizeError(err error) error {
	if err == nil {
		return nil
	}
	if msg := sanitizeErrorText(err.Error()); msg != err.Error() {
		return errors.New(msg)
	}
	return err
}

package server

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"

	"github.com/gofiber/fiber/v3"
)

const ingestRetryAfterSeconds = "5"

// ingestStoreError maps a durable-store write failure to an HTTP error.
// Validation and other client errors stay 400. When Postgres is unavailable
// or times out, the response is 503 with Retry-After so exporters can back off.
func ingestStoreError(c fiber.Ctx, err error) error {
	if err == nil {
		return nil
	}
	if isUnavailable(err) {
		c.Set("Retry-After", ingestRetryAfterSeconds)
		return fiber.NewError(fiber.StatusServiceUnavailable, "temporarily unavailable")
	}
	return fiber.NewError(fiber.StatusBadRequest, err.Error())
}

func isUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	if _, ok := errors.AsType[*net.OpError](err); ok {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"connection refused",
		"connection reset",
		"connection aborted",
		"broken pipe",
		"i/o timeout",
		"no such host",
		"server closed the connection",
		"too many clients",
		"remaining connection slots",
		"the database system is",
		"sql: database is closed",
		"driver: bad connection",
		"failed to connect",
		"connect: ",
		"dial tcp",
		"eof",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

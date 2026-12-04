package server

import (
	"github.com/gofiber/fiber/v3"
	"github.com/sysatom/lynx/version"
)

// handleVersion returns the running build identity (public, no auth).
func handleVersion(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"version":    version.Buildtags,
		"buildstamp": version.Buildstamp,
	})
}

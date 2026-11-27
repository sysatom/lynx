package server

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func (*App) handleStatic(c fiber.Ctx) error {
	rel := strings.TrimPrefix(c.Path(), "/static/")
	rel = filepath.Clean("/" + rel)
	rel = strings.TrimPrefix(rel, string(filepath.Separator))
	if strings.Contains(rel, "..") {
		return fiber.ErrForbidden
	}
	full := filepath.Join("public", rel)
	if st, err := os.Stat(full); err != nil || st.IsDir() {
		return fiber.ErrNotFound
	}
	return c.SendFile(full)
}

package resume

import (
	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/gofiber/fiber/v3"
)

// RegisterRoutes mounts the signed-in user's resume under api/resume.
func RegisterRoutes(api fiber.Router, h *Handler) {
	g := api.Group("/resume", noStore)
	g.Get("", auth.RequireUser, h.Get)
	g.Put("", auth.RequireUser, h.Save)
	g.Delete("", auth.RequireUser, h.Delete)
}

// noStore keeps resume text out of browser and proxy caches.
func noStore(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Next()
}

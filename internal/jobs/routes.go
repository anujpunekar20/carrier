package jobs

import (
	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/gofiber/fiber/v3"
)

// RegisterRoutes mounts the job and application routes under api/jobs.
func RegisterRoutes(api fiber.Router, h *Handler) {
	g := api.Group("/jobs")
	g.Get("/list", h.ListJobs)
	g.Get("/:id", h.GetJob)
	g.Put("/:id/application", auth.RequireUser, h.SaveApplication)
	g.Delete("/:id/application", auth.RequireUser, h.DeleteApplication)
}

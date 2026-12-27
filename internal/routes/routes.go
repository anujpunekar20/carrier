package routes

import (
	"github.com/anujpunekar20/carrier/internal/handlers"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/gofiber/fiber/v3"
)

func Register(app *fiber.App, jobHandler *handlers.JobHandler, authHandler *handlers.AuthHandler) {
	api := app.Group("/api/v1")
	jobs := api.Group("/jobs")

	jobs.Get("/list", jobHandler.ListJobs)
	jobs.Get("/:id", jobHandler.GetJob)
	jobs.Put("/:id/application", middleware.RequireUser, jobHandler.SaveApplication)
	jobs.Delete("/:id/application", middleware.RequireUser, jobHandler.DeleteApplication)

	auth := api.Group("/auth")
	auth.Get("/google", authHandler.Login)
	auth.Get("/google/callback", authHandler.Callback)
	auth.Post("/logout", authHandler.Logout)
	auth.Get("/me", middleware.RequireUser, authHandler.Me)
}

package main

import (
	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/resume"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/anujpunekar20/carrier/internal/web"
	"github.com/gofiber/fiber/v3"
)

// newApp holds every route. Their order matters: the website answers whatever
// is left, so it comes last.
func newApp(cfg config.Config, client *ent.Client) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	middleware.Register(app, cfg.AppURL)

	// The host restarts the app when this fails, so it doesn't ask the database.
	app.Get("/healthz", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	authSvc := auth.NewService(client)
	oauthCfg, exchange := auth.NewGoogle(
		cfg.GoogleClientID,
		cfg.GoogleClientSecret,
		cfg.AppURL+"/api/v1/auth/google/callback",
	)

	api := app.Group("/api/v1", auth.Session(authSvc))
	jobs.RegisterRoutes(api, jobs.NewHandler(jobs.NewService(client)))
	auth.RegisterRoutes(api, auth.NewHandler(authSvc, oauthCfg, exchange, cfg.AppURL))

	// Without a key the API still runs; saving a resume answers 503.
	resumeSvc := resume.NewService(client, voyage.New(cfg.VoyageAPIKey).Embed)
	resume.RegisterRoutes(api, resume.NewHandler(resumeSvc))

	// Unknown API paths are never a page of the website. HEAD is left out: Fiber
	// adds it from GET, after the HEAD of every route above, which it would hide
	// if registered here.
	app.Add(
		[]string{
			fiber.MethodGet,
			fiber.MethodPost,
			fiber.MethodPut,
			fiber.MethodPatch,
			fiber.MethodDelete,
		},
		"/api/*",
		func(fiber.Ctx) error { return fiber.ErrNotFound },
	)

	web.Register(app, cfg.WebDir)
	return app
}

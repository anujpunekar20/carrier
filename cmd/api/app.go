package main

import (
	"log"
	"strings"
	"time"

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
	if cfg.ClientIPHeader == "" && strings.HasPrefix(cfg.AppURL, "https://") {
		log.Print("CLIENT_IP_HEADER is empty: behind a proxy, all visitors share one request limit")
	}
	app := fiber.New(fiber.Config{
		ErrorHandler:   middleware.ErrorHandler,
		BodyLimit:      512 * 1024,
		ReadBufferSize: 16 * 1024, // all headers: a search is in the address, the referrer and the sign-in cookie
		ReadTimeout:    10 * time.Second,
		IdleTimeout:    2 * time.Minute, // otherwise ReadTimeout, which cuts a proxy's idle connections

		// Only a proxy on this machine or network may say who the visitor is.
		TrustProxy:         cfg.ClientIPHeader != "",
		TrustProxyConfig:   fiber.TrustProxyConfig{Loopback: true, Private: true},
		ProxyHeader:        cfg.ClientIPHeader,
		EnableIPValidation: true,
	})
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

	authHandler := auth.NewHandler(authSvc, oauthCfg, exchange, cfg.AppURL)
	auth.RegisterSignIn(app.Group("/api/v1"), authHandler)

	// Before the session, so that a blocked request never reaches the database.
	app.Use("/api", middleware.Limit(120, time.Minute, middleware.IPKey), middleware.ValidText)

	api := app.Group("/api/v1", auth.Session(authSvc))
	jobs.RegisterRoutes(api, jobs.NewHandler(jobs.NewService(client)))
	auth.RegisterRoutes(api, authHandler)

	// Without a key the API still runs; saving a resume answers 503.
	var embed voyage.EmbedFunc
	if cfg.VoyageAPIKey != "" {
		embed = voyage.New(cfg.VoyageAPIKey).Embed
	}
	resumeSvc := resume.NewService(client, embed)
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

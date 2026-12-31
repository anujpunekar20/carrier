package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/anujpunekar20/carrier/internal/ent/migrate"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/resume"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/gofiber/fiber/v3"
)

func main() {
	cfg, err := config.NewConfig(".env")
	if err != nil {
		log.Fatal(err)
	}

	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" || cfg.AppURL == "" {
		log.Fatal("GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET and APP_URL must be set")
	}

	client, err := database.NewDB(*cfg)
	if err != nil {
		log.Fatal(err)
	}

	if err := client.Schema.Create(
		context.Background(),
		migrate.WithDropIndex(true),
		migrate.WithDropColumn(true),
	); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	svc := jobs.NewService(client)
	handler := jobs.NewHandler(svc)

	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})

	authSvc := auth.NewService(client)
	oauthCfg, exchange := auth.NewGoogle(
		cfg.GoogleClientID,
		cfg.GoogleClientSecret,
		cfg.AppURL+"/api/v1/auth/google/callback",
	)

	middleware.Register(app, cfg.AppURL)
	app.Use(auth.Session(authSvc))

	api := app.Group("/api/v1")
	jobs.RegisterRoutes(api, handler)
	auth.RegisterRoutes(api, auth.NewHandler(authSvc, oauthCfg, exchange, cfg.AppURL))

	// Without a key the API still runs; saving a resume answers 503.
	resumeSvc := resume.NewService(client, voyage.New(cfg.VoyageAPIKey).Embed)
	resume.RegisterRoutes(api, resume.NewHandler(resumeSvc))

	go func() {
		if err := app.Listen(":" + cfg.Port); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	if err := app.Shutdown(); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}
	log.Println("Server stopped gracefully")

	if err := client.Close(); err != nil {
		log.Fatalf("DB shutdown failed: %v", err)
	}
}

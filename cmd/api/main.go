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
	"github.com/anujpunekar20/carrier/internal/middleware"
)

func main() {
	cfg, err := config.NewConfig(".env")
	if err != nil {
		log.Fatal(err)
	}

	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" || cfg.AppURL == "" {
		log.Fatal("GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET and APP_URL must be set")
	}

	ctx := context.Background()
	client, err := database.NewDB(*cfg)
	if err != nil {
		middleware.LogError(ctx, "open database (check the DB_ settings, DB_SSLMODE too)", err)
		os.Exit(1)
	}

	if err := database.Migrate(ctx, client); err != nil {
		middleware.LogError(ctx, "migrate database", err)
		os.Exit(1)
	}
	if err := auth.NewService(client).DeleteExpiredSessions(ctx); err != nil {
		middleware.LogError(ctx, "delete expired sessions", err)
	}

	app := newApp(*cfg, client)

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
		middleware.LogError(ctx, "close database", err)
		os.Exit(1)
	}
}

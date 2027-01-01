package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/database"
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

	if err := database.Migrate(context.Background(), client); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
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
		log.Fatalf("DB shutdown failed: %v", err)
	}
}

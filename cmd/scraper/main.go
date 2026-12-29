package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/anujpunekar20/carrier/internal/ent/migrate"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/scraper"
	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"github.com/anujpunekar20/carrier/internal/voyage"
)

func main() {
	cfg, err := config.NewConfig(".env")
	if err != nil {
		log.Fatal(err)
	}

	client, err := database.NewDB(*cfg)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)

	if err := client.Schema.Create(
		ctx,
		migrate.WithDropIndex(true),
		migrate.WithDropColumn(true),
	); err != nil {
		cancel()
		_ = client.Close()
		log.Fatalf("migrate: %v", err)
	}

	svc := jobs.NewService(client)

	runner := scraper.NewRunner(
		svc,
		sites.DefaultWeWorkRemotely(),
		sites.DefaultHackerNews(),
		sites.DefaultRemotive(),
		sites.DefaultJobicy(),
		sites.DefaultHimalayas(),
		sites.DefaultArbeitnow(),
		sites.DefaultWorkingNomads(),
		sites.DefaultGreenhouse(),
		sites.DefaultLever(),
		sites.DefaultAshby(),
	)

	runner.RunAll(ctx)
	cancel()

	embedJobs(svc, cfg.VoyageAPIKey)

	// print a count per source so you can verify the run worked
	// The scrape context may have expired by now.
	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
	total, err := client.Job.Query().Count(ctx)
	cancel()
	_ = client.Close()
	if err != nil {
		log.Printf("count query failed: %v", err)
		return
	}
	log.Printf("total jobs in DB: %d", total)
}

// embedJobs only logs: a failed embedding never fails the scrape.
func embedJobs(svc *jobs.Service, apiKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	n, err := svc.EmbedPending(ctx, voyage.New(apiKey).Embed)
	switch {
	case errors.Is(err, voyage.ErrNotConfigured):
		log.Print("embedding skipped: VOYAGE_API_KEY not set")
	case err != nil:
		log.Printf("embedding failed after %d jobs: %v", n, err)
	default:
		log.Printf("embedded %d jobs", n)
	}
}

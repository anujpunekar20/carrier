package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/scraper"
	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/lib/pq"
)

func main() {
	cfg, err := config.NewConfig(".env")
	if err != nil {
		log.Fatal(err)
	}

	// The log is public on GitHub, and a database error can name the server or user.
	client, err := database.NewDB(*cfg)
	if err != nil {
		middleware.LogError(context.Background(), "open database", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)

	// Only the API changes tables: an outdated scraper must not.
	if err := database.CheckSchema(ctx, client); err != nil {
		op := "check database"
		// 42P01 is a missing table, 42703 a missing column.
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && (pqErr.Code == "42P01" || pqErr.Code == "42703") {
			op = "database isn't ready: start the API once, then run the scraper again"
		}
		middleware.LogError(ctx, op, err)
		cancel()
		_ = client.Close()
		os.Exit(1)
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

	ok := true
	if err := runner.RunAll(ctx); err != nil {
		log.Printf("scrape failed: %v", err)
		ok = false
	}
	cancel()

	ok = embedJobs(svc, voyage.New(cfg.VoyageAPIKey).Embed) && ok

	// print a count per source so you can verify the run worked
	// The scrape context may have expired by now.
	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
	total, err := client.Job.Query().Count(ctx)
	if err != nil {
		middleware.LogError(ctx, "count query failed", err)
		ok = false
	} else {
		log.Printf("total jobs in DB: %d", total)
	}
	cancel()
	_ = client.Close()
	if !ok {
		os.Exit(1)
	}
}

// embedJobs reports whether the database worked. Voyage failing is only logged:
// the jobs are saved, and the next run embeds them.
func embedJobs(svc *jobs.Service, embed voyage.EmbedFunc) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	var voyageErr error
	n, err := svc.EmbedPending(ctx, func(ctx context.Context, kind voyage.InputType, texts []string) ([][]float32, error) {
		vectors, err := embed(ctx, kind, texts)
		voyageErr = err
		return vectors, err
	})
	switch {
	case errors.Is(err, voyage.ErrNotConfigured):
		log.Print("embedding skipped: VOYAGE_API_KEY not set")
	case voyageErr != nil: // its text never holds the key or the jobs
		log.Printf("embedding failed after %d jobs: %v", n, voyageErr)
	case err != nil:
		middleware.LogError(ctx, fmt.Sprintf("embedding failed after %d jobs", n), err)
		return false
	default:
		log.Printf("embedded %d jobs", n)
	}
	return true
}

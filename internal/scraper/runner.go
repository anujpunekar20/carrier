package scraper

import (
	"context"
	"log"
	"time"

	"github.com/anujpunekar20/carrier/internal/services"
)

// Runner orchestrates a set of Scrapers and persists results via JobService.
type Runner struct {
	scrapers []Scraper
	jobs     *services.JobService
}

// NewRunner wires the runner. Follows the same constructor-injection pattern
// as the rest of the codebase: *ent.Client → JobService → Runner.
func NewRunner(jobs *services.JobService, scrapers ...Scraper) *Runner {
	return &Runner{jobs: jobs, scrapers: scrapers}
}

// RunAll runs every registered scraper sequentially.
// A scraper error is logged but does not abort subsequent scrapers.
func (r *Runner) RunAll(ctx context.Context) {
	for _, s := range r.scrapers {
		r.run(ctx, s)
	}
}

func (r *Runner) run(ctx context.Context, s Scraper) {
	jobs, scrapeErr := s.Scrape(ctx)
	if scrapeErr != nil {
		log.Printf("[scraper] %s: scrape error: %v", s.Name(), scrapeErr)
	}

	now := time.Now()
	created, updated, failed, skipped := 0, 0, 0, 0

	for _, j := range jobs {
		if !IsTechRole(j.Title) {
			skipped++
			continue
		}
		isNew, err := r.jobs.UpsertScrapedJob(ctx, services.CreateJobInput{
			Title:           j.Title,
			Company:         j.Company,
			URL:             j.URL,
			Source:          s.Name(),
			ScrapedAt:       now,
			Location:        j.Location,
			Salary:          j.Salary,
			EmploymentType:  j.EmploymentType,
			Description:     j.Description,
			DescriptionHTML: j.DescriptionHTML,
			PostedOn:        j.PostedOn,
			Region:          Region(j.Location),
			Senior:          IsSenior(j.Title),
		})
		switch {
		case err != nil:
			failed++
			log.Printf("[scraper] %s: save %q: %v", s.Name(), j.URL, err)
		case isNew:
			created++
		default:
			updated++ // existing URL: scraped fields refreshed, status/notes untouched
		}
	}

	// Prune only after a clean run: a partial failure would wipe jobs that are still listed.
	pruned := 0
	if scrapeErr == nil {
		var err error
		if pruned, err = r.jobs.DeleteStale(ctx, s.Name(), now); err != nil {
			log.Printf("[scraper] %s: prune: %v", s.Name(), err)
		}
	}

	log.Printf("[scraper] %s: created=%d updated=%d failed=%d skipped=%d pruned=%d",
		s.Name(), created, updated, failed, skipped, pruned)
}

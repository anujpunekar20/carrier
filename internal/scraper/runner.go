package scraper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/middleware"
)

// Runner orchestrates a set of Scrapers and persists results via jobs.Service.
type Runner struct {
	scrapers []Scraper
	svc      *jobs.Service
}

// NewRunner wires the runner. Follows the same constructor-injection pattern
// as the rest of the codebase: *ent.Client → jobs.Service → Runner.
func NewRunner(svc *jobs.Service, scrapers ...Scraper) *Runner {
	return &Runner{svc: svc, scrapers: scrapers}
}

// RunAll runs every registered scraper sequentially.
// A scraper error is logged but does not abort subsequent scrapers.
// It returns an error, without details, if ctx ended, if the database failed or if
// no source gave anything. A job whose data Postgres refuses is only logged and
// counted, unless every job is refused: then the table is the problem.
func (r *Runner) RunAll(ctx context.Context) error {
	var total result
	sourcesFailed := 0
	for _, s := range r.scrapers {
		if ctx.Err() != nil {
			break
		}
		res := r.run(ctx, s)
		if res.sourceFailed {
			sourcesFailed++
		}
		total.dbFailed = total.dbFailed || res.dbFailed
		total.saved += res.saved
		total.failed += res.failed
	}
	switch {
	case ctx.Err() != nil:
		return errors.New("the run was cut off")
	case total.dbFailed, total.failed > 0 && total.saved == 0:
		return errors.New("the database failed")
	case sourcesFailed > 0 && sourcesFailed == len(r.scrapers):
		return errors.New("every source failed")
	}
	return nil
}

// result is what one source's run came to.
type result struct {
	sourceFailed bool
	dbFailed     bool
	saved        int
	failed       int
}

func (r *Runner) run(ctx context.Context, s Scraper) result {
	scraped, scrapeErr := s.Scrape(ctx)
	if scrapeErr != nil {
		log.Printf("[scraper] %s: scrape error: %v", s.Name(), scrapeErr)
	}

	// An error with jobs is a partial failure, such as one company's page.
	sourceFailed, dbFailed := scrapeErr != nil && len(scraped) == 0, false

	now := time.Now()
	created, updated, failed, skipped := 0, 0, 0, 0

	for _, j := range scraped {
		if ctx.Err() != nil {
			break
		}
		if !IsTechRole(j.Title) {
			skipped++
			continue
		}
		isNew, err := r.svc.UpsertScrapedJob(ctx, jobs.CreateJobInput{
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
			dbFailed = dbFailed || !refusedRow(err)
			middleware.LogError(ctx, fmt.Sprintf("[scraper] %s: save %q", s.Name(), j.URL), err)
		case isNew:
			created++
		default:
			updated++ // existing URL: scraped fields refreshed, status/notes untouched
		}
	}

	// Prune only after a clean run: a partial failure would wipe jobs that are still listed.
	pruned := 0
	switch {
	case scrapeErr != nil || ctx.Err() != nil:
	case failed > 0:
		log.Printf("[scraper] %s: prune skipped: %d not saved", s.Name(), failed)
	default:
		var err error
		if pruned, err = r.svc.DeleteStale(ctx, s.Name(), now); err != nil {
			dbFailed = true
			middleware.LogError(ctx, fmt.Sprintf("[scraper] %s: prune", s.Name()), err)
		}
	}

	log.Printf("[scraper] %s: created=%d updated=%d failed=%d skipped=%d pruned=%d",
		s.Name(), created, updated, failed, skipped, pruned)
	return result{
		sourceFailed: sourceFailed,
		dbFailed:     dbFailed,
		saved:        created + updated,
		failed:       failed,
	}
}

// refusedRow reports whether Postgres refused one job's data, which says nothing
// about the other jobs. Lost connections and missing rights are the database's.
func refusedRow(err error) bool {
	var pg interface{ SQLState() string }
	if !errors.As(err, &pg) || len(pg.SQLState()) != 5 {
		return false
	}
	switch pg.SQLState()[:2] {
	case "22", "23", "54": // bad value, broken constraint, too large
		return true
	}
	return false
}

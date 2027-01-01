package scraper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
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
		saved, sourceOK := r.run(ctx, s)
		if !sourceOK {
			sourcesFailed++
		}
		total.add(saved)
	}
	switch {
	case ctx.Err() != nil:
		return errors.New("the run was cut off")
	case total.dbFailed, total.failed > 0 && total.created+total.updated == 0:
		return errors.New("the database failed")
	case sourcesFailed > 0 && sourcesFailed == len(r.scrapers):
		return errors.New("every source failed")
	}
	return nil
}

// batchSize is how many jobs one statement saves: the database can be far away.
const batchSize = 100

// result is what saving jobs came to.
type result struct {
	created  int
	updated  int // existing URL: scraped fields refreshed, status/notes untouched
	failed   int
	dbFailed bool
}

func (r *result) add(other result) {
	r.created += other.created
	r.updated += other.updated
	r.failed += other.failed
	r.dbFailed = r.dbFailed || other.dbFailed
}

func (r *Runner) run(ctx context.Context, s Scraper) (saved result, sourceOK bool) {
	scraped, scrapeErr := s.Scrape(ctx)
	if scrapeErr != nil {
		log.Printf("[scraper] %s: scrape error: %v", s.Name(), scrapeErr)
	}

	// An error with jobs is a partial failure, such as one company's page.
	sourceOK = scrapeErr == nil || len(scraped) > 0

	now := time.Now()
	skipped := 0
	inputs := make([]jobs.CreateJobInput, 0, len(scraped))
	for _, j := range scraped {
		if !IsTechRole(j.Title) {
			skipped++
			continue
		}
		inputs = append(inputs, jobs.CreateJobInput{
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
	}
	for batch := range slices.Chunk(inputs, batchSize) {
		if ctx.Err() != nil {
			break
		}
		saved.add(r.save(ctx, s.Name(), batch))
	}

	// Prune only after a clean run: a partial failure would wipe jobs that are still listed.
	pruned := 0
	switch {
	case scrapeErr != nil || ctx.Err() != nil:
	case saved.failed > 0:
		log.Printf("[scraper] %s: prune skipped: %d not saved", s.Name(), saved.failed)
	default:
		var err error
		if pruned, err = r.svc.DeleteStale(ctx, s.Name(), now); err != nil {
			saved.dbFailed = true
			middleware.LogError(ctx, fmt.Sprintf("[scraper] %s: prune", s.Name()), err)
		}
	}

	log.Printf("[scraper] %s: created=%d updated=%d failed=%d skipped=%d pruned=%d",
		s.Name(), saved.created, saved.updated, saved.failed, skipped, pruned)
	return saved, sourceOK
}

// save saves a batch in one statement. If Postgres refuses it, each half is saved on
// its own, and so on down to the jobs that it refuses. Any other error ends it.
func (r *Runner) save(ctx context.Context, source string, batch []jobs.CreateJobInput) result {
	created, err := r.svc.UpsertScrapedJobs(ctx, batch)
	if err == nil {
		return result{created: created, updated: len(batch) - created}
	}
	if refusedRow(err) && len(batch) > 1 {
		half := len(batch) / 2
		res := r.save(ctx, source, batch[:half])
		res.add(r.save(ctx, source, batch[half:]))
		return res
	}
	what := fmt.Sprintf("%d jobs", len(batch))
	if len(batch) == 1 {
		what = strconv.Quote(batch[0].URL)
	}
	middleware.LogError(ctx, fmt.Sprintf("[scraper] %s: save %s", source, what), err)
	return result{failed: len(batch), dbFailed: !refusedRow(err)}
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

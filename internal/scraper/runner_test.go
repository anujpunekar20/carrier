package scraper_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/scraper"
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

// setup creates an isolated in-memory SQLite DB and returns the ent client and JobService.
func setup(t *testing.T) (*ent.Client, *services.JobService) {
	t.Helper()
	client := testutil.NewClient(t)
	return client, services.NewJobService(client)
}

// stubScraper implements Scraper with canned data for use in tests.
type stubScraper struct {
	name string
	jobs []scraper.Job
	err  error
}

func (s *stubScraper) Name() string { return s.name }
func (s *stubScraper) Scrape(_ context.Context) ([]scraper.Job, error) {
	return s.jobs, s.err
}

func makeJob(title, company, url string) scraper.Job {
	return scraper.Job{Title: title, Company: company, URL: url}
}

func TestRunner_SavesNewJobs(t *testing.T) {
	client, svc := setup(t)
	stub := &stubScraper{
		name: "test-source",
		jobs: []scraper.Job{
			makeJob("Engineer", "Acme", "https://example.com/1"),
			makeJob("Frontend Developer", "Globex", "https://example.com/2"),
		},
	}

	scraper.NewRunner(svc, stub).RunAll(t.Context())

	count, err := client.Job.Query().Count(t.Context())
	attest.Ok(t, err)
	attest.Equal(t, count, 2)

	jobs, _ := client.Job.Query().All(t.Context())
	for _, j := range jobs {
		attest.Equal(t, j.Source, "test-source")
		attest.False(t, j.ScrapedAt.IsZero())
	}
}

func TestRunner_DedupesByURL(t *testing.T) {
	client, svc := setup(t)
	stub := &stubScraper{
		name: "test-source",
		jobs: []scraper.Job{makeJob("Engineer", "Acme", "https://example.com/1")},
	}
	runner := scraper.NewRunner(svc, stub)

	runner.RunAll(t.Context())
	runner.RunAll(t.Context()) // second run — same URL

	count, err := client.Job.Query().Count(t.Context())
	attest.Ok(t, err)
	attest.Equal(t, count, 1) // still only 1 row
}

func TestRunner_RefreshesScrapedFieldsButPreservesUserEdits(t *testing.T) {
	client, svc := setup(t)
	old, oldHTML := "old text", "<p>old text</p>"
	stub := &stubScraper{
		name: "test-source",
		jobs: []scraper.Job{{
			Title: "Engineer", Company: "Acme", URL: "https://example.com/1",
			Description: &old, DescriptionHTML: &oldHTML,
		}},
	}
	runner := scraper.NewRunner(svc, stub)
	runner.RunAll(t.Context())

	// user tracks the job
	j := client.Job.Query().OnlyX(t.Context())
	u := client.User.Create().SetEmail("a@x").SaveX(t.Context())
	client.Application.Create().SetUserID(u.ID).SetJobID(j.ID).
		SetStatus(application.StatusApplied).SetNotes("called them").SaveX(t.Context())

	// source changes the posting
	newText, newHTML := "new text", "<p>new text</p>"
	stub.jobs[0].Title = "Senior Engineer"
	stub.jobs[0].Description, stub.jobs[0].DescriptionHTML = &newText, &newHTML
	runner.RunAll(t.Context())

	got := client.Job.GetX(t.Context(), j.ID)
	app := client.Application.Query().OnlyX(t.Context()) // user data preserved
	attest.Equal(t, app.Status, application.StatusApplied)
	attest.Equal(t, app.Notes, "called them")
	attest.Equal(t, got.Title, "Senior Engineer") // scraped data refreshed
	attest.Equal(t, got.Description, "new text")
	attest.Equal(t, got.DescriptionHTML, "<p>new text</p>")
}

func TestRunner_PartialScrapeError(t *testing.T) {
	client, svc := setup(t)
	stub := &stubScraper{
		name: "test-source",
		jobs: []scraper.Job{makeJob("Engineer", "Acme", "https://example.com/1")},
		err:  errors.New("network timeout"),
	}

	scraper.NewRunner(svc, stub).RunAll(t.Context())

	// partial results before the error should still be persisted
	count, err := client.Job.Query().Count(t.Context())
	attest.Ok(t, err)
	attest.Equal(t, count, 1)
}

func TestRunner_MultipleScrapers(t *testing.T) {
	client, svc := setup(t)
	s1 := &stubScraper{
		name: "source-a",
		jobs: []scraper.Job{makeJob("Engineer", "Acme", "https://a.com/1")},
	}
	s2 := &stubScraper{
		name: "source-b",
		jobs: []scraper.Job{makeJob("Frontend Developer", "Globex", "https://b.com/1")},
	}

	scraper.NewRunner(svc, s1, s2).RunAll(t.Context())

	jobs, err := client.Job.Query().Order(ent.Asc(job.FieldSource)).All(t.Context())
	attest.Ok(t, err)
	attest.Equal(t, len(jobs), 2)
	attest.Equal(t, jobs[0].Source, "source-a")
	attest.Equal(t, jobs[1].Source, "source-b")
}

func TestRunner_Filtering(t *testing.T) {
	t.Run("SkipsNonTechAndClassifies", func(t *testing.T) {
		client, svc := setup(t)
		india, usRemote := "Bengaluru, India", "Remote - US"
		stub := &stubScraper{name: "src", jobs: []scraper.Job{
			{Title: "Senior Backend Engineer", Company: "A", URL: "https://x/1", Location: &india},
			{Title: "Data Engineer", Company: "B", URL: "https://x/2", Location: &usRemote},
			makeJob("VP Creative", "C", "https://x/3"),
		}}
		scraper.NewRunner(svc, stub).RunAll(t.Context())

		jobs := client.Job.Query().Order(ent.Asc(job.FieldURL)).AllX(t.Context())
		attest.Equal(t, len(jobs), 2) // VP Creative skipped
		attest.True(t, jobs[0].Senior)
		attest.Equal(t, jobs[0].Region, "india")
		attest.False(t, jobs[1].Senior)
		attest.Equal(t, jobs[1].Region, "") // region-locked remote
	})

	// stale inserts a row last scraped a day ago, as if from an earlier run.
	stale := func(t *testing.T, client *ent.Client, url string, withApp bool) {
		t.Helper()
		j := client.Job.Create().SetTitle("Old Engineer").SetCompany("Z").SetURL(url).
			SetSource("src").SetScrapedAt(time.Now().Add(-24 * time.Hour)).
			SaveX(t.Context())
		if withApp {
			u := client.User.Create().SetEmail(url).SaveX(t.Context())
			client.Application.Create().SetUserID(u.ID).SetJobID(j.ID).SaveX(t.Context())
		}
	}
	fresh := []scraper.Job{makeJob("Backend Engineer", "A", "https://x/1")}

	t.Run("PrunesStaleOnCleanRun", func(t *testing.T) {
		client, svc := setup(t)
		stale(t, client, "https://x/gone", false)
		stale(t, client, "https://x/applied", true)
		scraper.NewRunner(svc, &stubScraper{name: "src", jobs: fresh}).RunAll(t.Context())

		attest.False(t, client.Job.Query().Where(job.URL("https://x/gone")).ExistX(t.Context()))
		attest.True(t, client.Job.Query().Where(job.URL("https://x/applied")).ExistX(t.Context())) // user's job kept
		attest.True(t, client.Job.Query().Where(job.URL("https://x/1")).ExistX(t.Context()))
	})

	t.Run("KeepsStaleOnScrapeError", func(t *testing.T) {
		client, svc := setup(t)
		stale(t, client, "https://x/gone", false)
		scraper.NewRunner(svc, &stubScraper{name: "src", jobs: fresh, err: errors.New("one company 404")}).RunAll(t.Context())

		attest.True(t, client.Job.Query().Where(job.URL("https://x/gone")).ExistX(t.Context()))
	})

	t.Run("PruneIsPerSource", func(t *testing.T) {
		client, svc := setup(t)
		stale(t, client, "https://x/gone", false)
		scraper.NewRunner(svc, &stubScraper{name: "other", jobs: fresh}).RunAll(t.Context())

		attest.True(t, client.Job.Query().Where(job.URL("https://x/gone")).ExistX(t.Context()))
	})
}

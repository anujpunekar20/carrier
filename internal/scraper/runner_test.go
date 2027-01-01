package scraper_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/scraper"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/lib/pq"
	"go.akshayshah.org/attest"
)

// setup creates an isolated in-memory SQLite DB and returns the ent client and jobs.Service.
func setup(t *testing.T) (*ent.Client, *jobs.Service) {
	t.Helper()
	client := testutil.NewClient(t)
	return client, jobs.NewService(client)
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

	attest.Ok(t, scraper.NewRunner(svc, stub).RunAll(t.Context()))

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

	attest.Ok(t, runner.RunAll(t.Context()))
	attest.Ok(t, runner.RunAll(t.Context())) // second run — same URL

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
	attest.Ok(t, runner.RunAll(t.Context()))

	// user tracks the job
	j := client.Job.Query().OnlyX(t.Context())
	u := client.User.Create().SetEmail("a@x").SaveX(t.Context())
	client.Application.Create().SetUserID(u.ID).SetJobID(j.ID).
		SetStatus(application.StatusApplied).SetNotes("called them").SaveX(t.Context())

	// source changes the posting
	newText, newHTML := "new text", "<p>new text</p>"
	stub.jobs[0].Title = "Senior Engineer"
	stub.jobs[0].Description, stub.jobs[0].DescriptionHTML = &newText, &newHTML
	attest.Ok(t, runner.RunAll(t.Context()))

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

	attest.Ok(t, scraper.NewRunner(svc, stub).RunAll(t.Context()))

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

	attest.Ok(t, scraper.NewRunner(svc, s1, s2).RunAll(t.Context()))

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
		attest.Ok(t, scraper.NewRunner(svc, stub).RunAll(t.Context()))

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
		attest.Ok(t, scraper.NewRunner(svc, &stubScraper{name: "src", jobs: fresh}).RunAll(t.Context()))

		attest.False(t, client.Job.Query().Where(job.URL("https://x/gone")).ExistX(t.Context()))
		attest.True(t, client.Job.Query().Where(job.URL("https://x/applied")).ExistX(t.Context())) // user's job kept
		attest.True(t, client.Job.Query().Where(job.URL("https://x/1")).ExistX(t.Context()))
	})

	t.Run("KeepsStaleOnScrapeError", func(t *testing.T) {
		client, svc := setup(t)
		stale(t, client, "https://x/gone", false)
		attest.Ok(t, scraper.NewRunner(svc, &stubScraper{name: "src", jobs: fresh, err: errors.New("one company 404")}).RunAll(t.Context()))

		attest.True(t, client.Job.Query().Where(job.URL("https://x/gone")).ExistX(t.Context()))
	})

	t.Run("PruneIsPerSource", func(t *testing.T) {
		client, svc := setup(t)
		stale(t, client, "https://x/gone", false)
		attest.Ok(t, scraper.NewRunner(svc, &stubScraper{name: "other", jobs: fresh}).RunAll(t.Context()))

		attest.True(t, client.Job.Query().Where(job.URL("https://x/gone")).ExistX(t.Context()))
	})
}

// secret stands for what a database error's text can quote.
const secret = "db.example.com user=secret"

// failOn makes every write to jobs that matches fail with err.
func failOn(client *ent.Client, err error, match func(*ent.JobMutation) bool) {
	client.Job.Use(func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			if jm, ok := m.(*ent.JobMutation); ok && match(jm) {
				return nil, err
			}
			return next.Mutate(ctx, m)
		})
	})
}

// slowScraper is still fetching when the run's time is up.
type slowScraper struct{}

func (slowScraper) Name() string { return "slow" }
func (slowScraper) Scrape(ctx context.Context) ([]scraper.Job, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunner_CutOff(t *testing.T) {
	source := &stubScraper{name: "good", jobs: []scraper.Job{
		makeJob("Engineer", "Acme", "https://example.com/1"),
		makeJob("Engineer", "Acme", "https://example.com/2"),
	}}

	t.Run("WhileFetching", func(t *testing.T) {
		_, svc := setup(t)
		out := captureLog(t)
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		err := scraper.NewRunner(svc, source, slowScraper{}, &stubScraper{name: "next"}).RunAll(ctx)

		attest.Error(t, err)
		attest.True(t, strings.Contains(err.Error(), "cut off"), attest.Sprintf("error: %v", err))
		attest.False(t, strings.Contains(out.String(), "next:"), attest.Sprintf("log: %s", out))
	})

	t.Run("WhileSaving", func(t *testing.T) {
		client, svc := setup(t)
		out := captureLog(t)
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		client.Job.Use(func(ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(ctx context.Context, _ ent.Mutation) (ent.Value, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			})
		})

		err := scraper.NewRunner(svc, source).RunAll(ctx)

		attest.Error(t, err)
		attest.True(t, strings.Contains(err.Error(), "cut off"), attest.Sprintf("error: %v", err))
		attest.Equal(t, strings.Count(out.String(), "save "), 1, attest.Sprintf("log: %s", out))
		attest.False(t, strings.Contains(out.String(), "prune:"), attest.Sprintf("log: %s", out))
	})
}

// batchJobs returns n jobs, more than fit in one batch.
func batchJobs(n int) []scraper.Job {
	out := make([]scraper.Job, n)
	for i := range out {
		out[i] = makeJob("Engineer", "Acme", fmt.Sprintf("https://example.com/%03d", i))
	}
	return out
}

// longText can't be compressed, which Postgres would try.
func longText() string {
	var b strings.Builder
	for range 400 {
		b.WriteString(rand.Text())
	}
	return b.String()
}

func TestRunner_Batches(t *testing.T) {
	t.Run("LostConnectionIsTriedOncePerBatch", func(t *testing.T) {
		client, svc := setup(t)
		tries := 0
		failOn(client, io.ErrUnexpectedEOF, func(m *ent.JobMutation) bool {
			url, _ := m.URL()
			if url != "https://example.com/142" {
				return false
			}
			tries++
			return true
		})
		out := captureLog(t)
		attest.Error(t, scraper.NewRunner(svc, &stubScraper{name: "src", jobs: batchJobs(250)}).RunAll(t.Context()))
		attest.Equal(t, tries, 1)
		attest.True(t, strings.Contains(out.String(), "save 100 jobs: "), attest.Sprintf("log: %s", out))
		attest.True(t, strings.Contains(out.String(), "created=150 updated=0 failed=100"), attest.Sprintf("log: %s", out))
	})

	// What Postgres itself refuses, and how it reports it.
	t.Run("RefusedRows", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		svc := jobs.NewService(client)
		source := &stubScraper{name: "src", jobs: batchJobs(250)}
		attest.Ok(t, scraper.NewRunner(svc, source).RunAll(t.Context()))

		nul := "a\x00b"
		source.jobs = append(source.jobs, batchJobs(252)[250:]...)
		source.jobs[7].Description = &nul
		source.jobs[120].URL = "https://example.com/" + longText() // too long for the index
		source.jobs[121].URL = "https://example.com/\xff"
		out := captureLog(t)
		attest.Ok(t, scraper.NewRunner(svc, source).RunAll(t.Context()))

		attest.Equal(t, strings.Count(out.String(), ": save "), 3, attest.Sprintf("log: %s", out))
		for _, want := range []string{
			`save "https://example.com/007": SQLSTATE 22021`,
			"SQLSTATE 54000",
			`save "https://example.com/\xff": SQLSTATE 22021`,
			"created=2 updated=247 failed=3",
		} {
			attest.True(t, strings.Contains(out.String(), want), attest.Sprintf("want %s, log: %s", want, out))
		}
		attest.Equal(t, client.Job.Query().CountX(t.Context()), 252)
	})
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &out
}

func TestRunner_Result(t *testing.T) {
	good := &stubScraper{name: "good", jobs: []scraper.Job{
		makeJob("Engineer", "Acme", "https://example.com/1"),
		makeJob("Engineer", "Acme", "https://example.com/2"),
	}}
	blocked := &stubScraper{name: "blocked", err: errors.New("status 403")}
	partial := &stubScraper{
		name: "partial",
		jobs: []scraper.Job{makeJob("Engineer", "Acme", "https://example.com/3")},
		err:  errors.New("one company 404"),
	}

	t.Run("Sources", func(t *testing.T) {
		for name, tc := range map[string]struct {
			scrapers []scraper.Scraper
			wantErr  bool
		}{
			"OneFailed":   {[]scraper.Scraper{blocked, good}, false},
			"OnlyPartial": {[]scraper.Scraper{blocked, partial}, false},
			"AllFailed":   {[]scraper.Scraper{blocked, blocked}, true},
		} {
			t.Run(name, func(t *testing.T) {
				_, svc := setup(t)
				err := scraper.NewRunner(svc, tc.scrapers...).RunAll(t.Context())
				attest.Equal(t, err != nil, tc.wantErr, attest.Sprintf("error: %v", err))
			})
		}
	})

	t.Run("OnlyJobOfOneSourceRefused", func(t *testing.T) {
		client, svc := setup(t)
		failOn(client, &pq.Error{Code: "22021"}, func(m *ent.JobMutation) bool {
			url, _ := m.URL()
			return url == "https://example.com/3"
		})
		out := captureLog(t)
		single := &stubScraper{name: "single", jobs: partial.jobs}
		attest.Ok(t, scraper.NewRunner(svc, single, good).RunAll(t.Context()))
		attest.True(t, strings.Contains(out.String(), "single: prune skipped"), attest.Sprintf("log: %s", out))
	})

	t.Run("Database", func(t *testing.T) {
		second := func(m *ent.JobMutation) bool {
			url, _ := m.URL()
			return url == "https://example.com/2"
		}
		for name, tc := range map[string]struct {
			err     error
			match   func(*ent.JobMutation) bool
			wantErr bool
			wantLog string
		}{
			"RefusedRow": {
				err:     &pq.Error{Code: "22021", Message: secret},
				match:   second,
				wantLog: `save "https://example.com/2": SQLSTATE 22021`,
			},
			// Such as a required column that an older scraper doesn't know.
			"RefusedEveryRow": {
				err:     &pq.Error{Code: "23502", Message: secret},
				match:   func(m *ent.JobMutation) bool { return m.Op().Is(ent.OpCreate) },
				wantErr: true,
				wantLog: `save "https://example.com/1": SQLSTATE 23502`,
			},
			"LostConnection": {
				err:     fmt.Errorf("dial %s: %w", secret, io.ErrUnexpectedEOF),
				match:   second,
				wantErr: true,
				wantLog: "save 2 jobs: *errors.errorString",
			},
			"Prune": {
				err:     &pq.Error{Code: "42501", Message: secret},
				match:   func(m *ent.JobMutation) bool { return m.Op().Is(ent.OpDelete) },
				wantErr: true,
				wantLog: "prune: SQLSTATE 42501",
			},
		} {
			t.Run(name, func(t *testing.T) {
				client, svc := setup(t)
				client.Job.
					Create().
					SetTitle("Old Engineer").
					SetCompany("Z").
					SetURL("https://example.com/old").
					SetSource("good").
					SetScrapedAt(time.Now().Add(-24 * time.Hour)).
					SaveX(t.Context())
				failOn(client, tc.err, tc.match)
				out := captureLog(t)

				err := scraper.NewRunner(svc, good).RunAll(t.Context())

				attest.Equal(t, err != nil, tc.wantErr, attest.Sprintf("error: %v", err))
				attest.True(t, strings.Contains(out.String(), tc.wantLog), attest.Sprintf("log: %s", out.String()))
				attest.False(t, strings.Contains(fmt.Sprint(out.String(), err), "secret"))
				// A job that couldn't be saved looks like one the source dropped.
				attest.True(t, client.Job.Query().Where(job.URL("https://example.com/old")).ExistX(t.Context()))
			})
		}
	})
}

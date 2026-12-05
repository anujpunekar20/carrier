package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

func TestWeWorkRemotely_Scrape(t *testing.T) {
	t.Run("parses rss items correctly", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attest.Equal(t, r.URL.Path, "/categories/remote-programming-jobs.rss")
			http.ServeFile(w, r, "testdata/weworkremotely_jobs.rss")
		}))
		defer ts.Close()

		s := sites.NewWeWorkRemotely(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// fixture has 4 items; 2 are malformed (no "Company: " prefix, no guid)
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Title, "Software Engineer")
		attest.Equal(t, jobs[0].Company, "Acme Corp")
		attest.Equal(t, *jobs[0].Location, "Anywhere in the World")
		attest.Equal(t, jobs[0].URL, "https://weworkremotely.com/remote-jobs/acme-corp-software-engineer")
		attest.Equal(t, jobs[0].PostedOn.Format(time.RFC3339), "2026-11-14T17:00:40Z")
		attest.Equal(t, *jobs[0].Description, "Build things.\n\n- Go\n- Postgres")
		attest.Equal(t, *jobs[0].DescriptionHTML, "<p>Build things.</p><ul><li>Go</li><li>Postgres</li></ul>") // <script> stripped

		attest.Equal(t, jobs[1].Company, "Globex")
		attest.Equal(t, jobs[1].Location, (*string)(nil))
		attest.Equal(t, jobs[1].PostedOn, (*time.Time)(nil))
		attest.Equal(t, jobs[1].Description, (*string)(nil))
	})

	t.Run("empty page returns empty slice", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
		}))
		defer ts.Close()

		s := sites.NewWeWorkRemotely(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer ts.Close()

		s := sites.NewWeWorkRemotely(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})

	t.Run("context cancellation returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, "testdata/weworkremotely_jobs.rss")
		}))
		defer ts.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel() // cancel before the request

		s := sites.NewWeWorkRemotely(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

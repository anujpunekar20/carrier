package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

const workingnomadsFixture = `[
  {
    "title": "Backend Engineer",
    "company_name": "Acme",
    "url": "https://workingnomads.com/jobs/1",
    "location": "Worldwide",
    "description": "<p>Build remote APIs.</p>",
    "category_name": "Development",
    "pub_date": "2024-03-01T09:00:00Z"
  },
  {
    "title": "Marketing Manager",
    "company_name": "Globex",
    "url": "https://workingnomads.com/jobs/2",
    "location": "",
    "description": "",
    "category_name": "Marketing",
    "pub_date": ""
  },
  {
    "title": "",
    "company_name": "NoTitle",
    "url": "https://workingnomads.com/jobs/3",
    "category_name": "Development"
  }
]`

func TestWorkingNomads_Scrape(t *testing.T) {
	t.Run("parses dev jobs and filters non-dev categories", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(workingnomadsFixture))
		}))
		defer ts.Close()

		s := sites.NewWorkingNomads(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// marketing category skipped, missing title skipped; expect 1
		attest.Equal(t, len(jobs), 1)

		attest.Equal(t, jobs[0].Title, "Backend Engineer")
		attest.Equal(t, jobs[0].Company, "Acme")
		attest.Equal(t, jobs[0].URL, "https://workingnomads.com/jobs/1")
		attest.Equal(t, *jobs[0].Location, "Worldwide")
		attest.Equal(t, *jobs[0].Description, "Build remote APIs.")
		attest.NotZero(t, jobs[0].PostedOn)
	})

	t.Run("empty list returns empty slice", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
		}))
		defer ts.Close()

		s := sites.NewWorkingNomads(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer ts.Close()

		s := sites.NewWorkingNomads(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})

	t.Run("context cancellation returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`[]`))
		}))
		defer ts.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		s := sites.NewWorkingNomads(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

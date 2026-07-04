package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

const arbeitnowFixture = `{
  "data": [
    {
      "title": "Senior Go Engineer",
      "company_name": "Acme",
      "url": "https://arbeitnow.com/jobs/1",
      "location": "Berlin",
      "remote": true,
      "job_types": ["full_time"],
      "description": "<p>Build great things remotely.</p>",
      "created_at": 1706745600
    },
    {
      "title": "On-site Developer",
      "company_name": "Local Co",
      "url": "https://arbeitnow.com/jobs/2",
      "location": "Munich",
      "remote": false,
      "job_types": [],
      "description": "",
      "created_at": 0
    },
    {
      "title": "",
      "company_name": "NoTitle",
      "url": "https://arbeitnow.com/jobs/3",
      "remote": true
    }
  ]
}`

func TestArbeitnow_Scrape(t *testing.T) {
	t.Run("parses remote jobs and skips on-site and invalid", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(arbeitnowFixture))
		}))
		defer ts.Close()

		s := sites.NewArbeitnow(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// on-site job skipped, missing title skipped; expect 1
		attest.Equal(t, len(jobs), 1)

		attest.Equal(t, jobs[0].Title, "Senior Go Engineer")
		attest.Equal(t, jobs[0].Company, "Acme")
		attest.Equal(t, jobs[0].URL, "https://arbeitnow.com/jobs/1")
		attest.Equal(t, *jobs[0].Location, "Berlin")
		attest.Equal(t, *jobs[0].EmploymentType, "full_time")
		attest.Equal(t, *jobs[0].Description, "Build great things remotely.")
		attest.NotZero(t, jobs[0].PostedOn)
	})

	t.Run("empty data returns empty slice", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
		}))
		defer ts.Close()

		s := sites.NewArbeitnow(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer ts.Close()

		s := sites.NewArbeitnow(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})

	t.Run("context cancellation returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"data":[]}`))
		}))
		defer ts.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		s := sites.NewArbeitnow(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

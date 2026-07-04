package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

const remotiveFixture = `{
  "jobs": [
    {
      "title": "Senior Go Engineer",
      "company_name": "Acme",
      "url": "https://remotive.com/jobs/1",
      "candidate_required_location": "Worldwide",
      "salary": "$120k-$160k",
      "job_type": "full_time",
      "description": "<p>Build great things.</p>",
      "publication_date": "2024-01-15T00:00:00Z"
    },
    {
      "title": "Frontend Dev",
      "company_name": "Globex",
      "url": "https://remotive.com/jobs/2",
      "candidate_required_location": "",
      "salary": "",
      "job_type": "contract",
      "description": "",
      "publication_date": ""
    },
    {
      "title": "",
      "company_name": "MissingTitle",
      "url": "https://remotive.com/jobs/3"
    }
  ]
}`

func TestRemotive_Scrape(t *testing.T) {
	t.Run("parses jobs correctly", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(remotiveFixture))
		}))
		defer ts.Close()

		s := sites.NewRemotive(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// third job has empty title — skipped; expect 2
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Title, "Senior Go Engineer")
		attest.Equal(t, jobs[0].Company, "Acme")
		attest.Equal(t, jobs[0].URL, "https://remotive.com/jobs/1")
		attest.Equal(t, *jobs[0].Location, "Worldwide")
		attest.Equal(t, *jobs[0].Salary, "$120k-$160k")
		attest.Equal(t, *jobs[0].EmploymentType, "full_time")
		attest.Equal(t, *jobs[0].Description, "Build great things.")
		attest.NotZero(t, jobs[0].PostedOn)

		attest.Equal(t, jobs[1].Title, "Frontend Dev")
		attest.Equal(t, jobs[1].Location, (*string)(nil))
		attest.Equal(t, jobs[1].Salary, (*string)(nil))
		attest.Equal(t, jobs[1].Description, (*string)(nil))
		attest.Equal(t, jobs[1].PostedOn, nil)
	})

	t.Run("empty jobs list", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jobs":[]}`))
		}))
		defer ts.Close()

		s := sites.NewRemotive(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer ts.Close()

		s := sites.NewRemotive(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})

	t.Run("context cancellation returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"jobs":[]}`))
		}))
		defer ts.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		s := sites.NewRemotive(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

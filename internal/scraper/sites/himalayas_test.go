package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

const himalayasFixture = `{
  "jobs": [
    {
      "title": "Staff Engineer",
      "companyName": "Peak Co",
      "applicationLink": "https://himalayas.app/jobs/1",
      "locationRestrictions": ["Remote"],
      "jobType": "Full-time",
      "description": "<p>Lead the team.</p>",
      "pubDate": 1706745600
    },
    {
      "title": "Data Scientist",
      "companyName": "Summit Ltd",
      "applicationLink": "https://himalayas.app/jobs/2",
      "locationRestrictions": [],
      "jobType": "",
      "description": "",
      "pubDate": 0
    },
    {
      "title": "",
      "companyName": "NoTitle",
      "applicationLink": "https://himalayas.app/jobs/3"
    }
  ]
}`

func TestHimalayas_Scrape(t *testing.T) {
	t.Run("parses jobs correctly", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(himalayasFixture))
		}))
		defer ts.Close()

		s := sites.NewHimalayas(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// third job has empty title — skipped; expect 2
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Title, "Staff Engineer")
		attest.Equal(t, jobs[0].Company, "Peak Co")
		attest.Equal(t, jobs[0].URL, "https://himalayas.app/jobs/1")
		attest.Equal(t, *jobs[0].Location, "Remote") // joined from array
		attest.Equal(t, *jobs[0].EmploymentType, "Full-time")
		attest.Equal(t, *jobs[0].Description, "Lead the team.")
		attest.NotZero(t, jobs[0].PostedOn)

		attest.Equal(t, jobs[1].Title, "Data Scientist")
		attest.Equal(t, jobs[1].Location, (*string)(nil))
		attest.Equal(t, jobs[1].EmploymentType, (*string)(nil))
		attest.Equal(t, jobs[1].Description, (*string)(nil))
		attest.Equal(t, jobs[1].PostedOn, nil)
	})

	t.Run("empty jobs list", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jobs":[]}`))
		}))
		defer ts.Close()

		s := sites.NewHimalayas(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer ts.Close()

		s := sites.NewHimalayas(ts.Client(), ts.URL)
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

		s := sites.NewHimalayas(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

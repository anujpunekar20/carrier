package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

const jobicyFixture = `{
  "jobs": [
    {
      "jobTitle": "Backend Engineer",
      "companyName": "TechCo",
      "url": "https://jobicy.com/jobs/1",
      "jobGeo": "USA",
      "jobType": ["full-time"],
      "jobDescription": "<p>Write backend code.</p><ul><li>Go</li><li>SQL</li></ul>",
      "pubDate": "2024-03-01 09:00:00"
    },
    {
      "jobTitle": "DevOps",
      "companyName": "Ops Inc",
      "url": "https://jobicy.com/jobs/2",
      "jobGeo": "",
      "jobType": [],
      "jobDescription": "",
      "pubDate": ""
    },
    {
      "jobTitle": "",
      "companyName": "NoTitle",
      "url": "https://jobicy.com/jobs/3"
    }
  ]
}`

func TestJobicy_Scrape(t *testing.T) {
	t.Run("parses jobs correctly", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(jobicyFixture))
		}))
		defer ts.Close()

		s := sites.NewJobicy(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// third job has empty title — skipped; expect 2
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Title, "Backend Engineer")
		attest.Equal(t, jobs[0].Company, "TechCo")
		attest.Equal(t, jobs[0].URL, "https://jobicy.com/jobs/1")
		attest.Equal(t, *jobs[0].Location, "USA")
		attest.Equal(t, *jobs[0].EmploymentType, "full-time") // joined from array
		attest.Equal(t, *jobs[0].Description, "Write backend code.\n\n- Go\n- SQL")
		attest.Equal(t, *jobs[0].DescriptionHTML, "<p>Write backend code.</p><ul><li>Go</li><li>SQL</li></ul>")
		attest.NotZero(t, jobs[0].PostedOn)

		attest.Equal(t, jobs[1].Title, "DevOps")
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

		s := sites.NewJobicy(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer ts.Close()

		s := sites.NewJobicy(ts.Client(), ts.URL)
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

		s := sites.NewJobicy(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

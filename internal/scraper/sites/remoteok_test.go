package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

// RemoteOK's API always starts with a disclaimer object as the first element.
const remoteOKFixture = `[
  {"legal": "This data may not be used for any commercial purpose"},
  {
    "slug": "software-engineer-acme-123",
    "company": "Acme",
    "position": "Software Engineer",
    "url": "https://remoteok.com/jobs/123",
    "location": "Worldwide",
    "description": "<p>Great opportunity.</p>",
    "tags": ["go", "backend"],
    "date": "2024-02-10T12:00:00Z"
  },
  {
    "slug": "devops-globex-456",
    "company": "Globex",
    "position": "DevOps Engineer",
    "url": "https://remoteok.com/jobs/456",
    "location": "",
    "description": "",
    "tags": [],
    "date": ""
  },
  {
    "slug": "missing-position",
    "company": "NoPos",
    "position": "",
    "url": "https://remoteok.com/jobs/789"
  }
]`

func TestRemoteOK_Scrape(t *testing.T) {
	t.Run("parses jobs correctly and skips disclaimer", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Verify User-Agent is set
			attest.NotZero(t, r.Header.Get("User-Agent"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(remoteOKFixture))
		}))
		defer ts.Close()

		s := sites.NewRemoteOK(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// disclaimer (index 0) skipped, missing position (index 3) skipped; expect 2
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Title, "Software Engineer")
		attest.Equal(t, jobs[0].Company, "Acme")
		attest.Equal(t, jobs[0].URL, "https://remoteok.com/jobs/123")
		attest.Equal(t, *jobs[0].Location, "Worldwide")
		attest.Equal(t, *jobs[0].Description, "Great opportunity.")
		attest.NotZero(t, jobs[0].PostedOn)

		attest.Equal(t, jobs[1].Title, "DevOps Engineer")
		attest.Equal(t, jobs[1].Location, (*string)(nil))
		attest.Equal(t, jobs[1].Description, (*string)(nil))
		attest.Equal(t, jobs[1].PostedOn, nil)
	})

	t.Run("only disclaimer in response returns empty slice", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"legal":"disclaimer only"}]`))
		}))
		defer ts.Close()

		s := sites.NewRemoteOK(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer ts.Close()

		s := sites.NewRemoteOK(ts.Client(), ts.URL)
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

		s := sites.NewRemoteOK(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

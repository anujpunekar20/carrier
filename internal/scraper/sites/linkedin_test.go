package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

func TestLinkedIn_Scrape(t *testing.T) {
	t.Run("parses job cards correctly", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, "testdata/linkedin_jobs.html")
		}))
		defer ts.Close()

		s := sites.NewLinkedIn(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		// 4 cards: 2 valid, 1 missing title, 1 missing link → expect 2
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Title, "Software Engineer")
		attest.Equal(t, jobs[0].Company, "Acme India")
		attest.Equal(t, *jobs[0].Location, "Bengaluru, Karnataka, India")
		attest.Equal(t, jobs[0].URL, "https://in.linkedin.com/jobs/view/software-engineer-at-acme-123456789")
		attest.NotZero(t, jobs[0].PostedOn)

		attest.Equal(t, jobs[1].Title, "Backend Developer")
		attest.Equal(t, jobs[1].Company, "Globex Corp")
		// query params stripped from URL
		attest.Equal(t, jobs[1].URL, "https://in.linkedin.com/jobs/view/backend-developer-at-globex-987654321")
	})

	t.Run("empty page returns empty slice", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<ul></ul>`))
		}))
		defer ts.Close()

		s := sites.NewLinkedIn(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 0)
	})

	t.Run("non-200 response returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer ts.Close()

		s := sites.NewLinkedIn(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})

	t.Run("context cancellation returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<ul></ul>`))
		}))
		defer ts.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		s := sites.NewLinkedIn(ts.Client(), ts.URL)
		_, err := s.Scrape(ctx)

		attest.Error(t, err)
	})
}

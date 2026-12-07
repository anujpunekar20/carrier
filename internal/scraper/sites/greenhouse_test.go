package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

func TestGreenhouse_Scrape(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/boards/stripe/jobs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		http.ServeFile(w, r, "testdata/greenhouse_jobs.json")
	}))
	defer ts.Close()

	t.Run("parses tech jobs", func(t *testing.T) {
		s := sites.NewGreenhouse(ts.Client(), ts.URL, []sites.Company{{Slug: "stripe", Name: "Stripe"}})
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 3) // the non-tech job is kept; the Runner filters it
		j := jobs[0]
		attest.Equal(t, j.Company, "Stripe")
		attest.Equal(t, j.URL, "https://stripe.com/jobs/search?gh_jid=8383460")
		attest.Zero(t, j.Location)
		attest.Equal(t, jobs[1].Title, "Backend Engineer, Payments Experiences")
		attest.Equal(t, j.PostedOn.Year(), 2026)
		attest.NotZero(t, j.Description)
		attest.False(t, strings.Contains(*j.Description, "&lt;"), attest.Sprint("description has escaped tags"))
		for _, tag := range []string{"<p", "<div", "<h", "<li"} {
			attest.False(t, strings.Contains(*j.Description, tag), attest.Sprint("description contains ", tag))
		}
		attest.True(t, strings.Contains(*j.DescriptionHTML, "<"), attest.Sprint("html missing"))
	})

	t.Run("bad slug doesn't lose good jobs", func(t *testing.T) {
		s := sites.NewGreenhouse(ts.Client(), ts.URL, []sites.Company{{Slug: "stripe", Name: "Stripe"}, {Slug: "nope", Name: "Nope"}})
		jobs, err := s.Scrape(context.Background())

		attest.Error(t, err)
		attest.Equal(t, len(jobs), 3) // the non-tech job is kept; the Runner filters it
	})
}

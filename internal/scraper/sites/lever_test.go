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

func TestLever_Scrape(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/postings/palantir" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		http.ServeFile(w, r, "testdata/lever_jobs.json")
	}))
	defer ts.Close()

	palantir := []sites.Company{{Slug: "palantir", Name: "Palantir"}}

	t.Run("parses tech jobs", func(t *testing.T) {
		jobs, err := sites.NewLever(ts.Client(), ts.URL, palantir).Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 3) // the non-tech job is kept; the Runner filters it
		attest.Equal(t, jobs[0].Title, "Backend Software Engineer - Data Connectors")
		attest.Equal(t, jobs[1].Title, "Backend Software Engineer - Infrastructure, Foundations")
		j := jobs[0]
		attest.Equal(t, j.Company, "Palantir")
		attest.Equal(t, j.URL, "https://jobs.lever.co/palantir/9aadca04-df88-4b46-95d8-c3b2628b30b0")
		attest.Equal(t, *j.Location, "New York, NY")
		attest.Equal(t, *j.EmploymentType, "Full-time")
		attest.Zero(t, j.Salary)
		attest.Equal(t, j.PostedOn.Year(), 2026)
		attest.NotZero(t, j.Description)
		// first lists entry heading proves lists were stitched in
		attest.True(t, strings.Contains(*j.Description, "Technologies We Use"), attest.Sprint("lists not stitched in"))
	})

	t.Run("maps salaryRange", func(t *testing.T) {
		// real posting from the fixture, with salaryRange added by hand
		body := `[{"text":"Backend Software Engineer - Data Connectors",
			"hostedUrl":"https://jobs.lever.co/palantir/9aadca04-df88-4b46-95d8-c3b2628b30b0",
			"categories":{"commitment":"Full-time","location":"New York, NY"},
			"createdAt":1793825826330,"description":"<div>Build things</div>","lists":[],"additional":"",
			"salaryRange":{"currency":"USD","interval":"per-year-salary","min":150000,"max":1000000.5}}]`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		defer srv.Close()

		jobs, err := sites.NewLever(srv.Client(), srv.URL, palantir).Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 1)
		attest.Equal(t, *jobs[0].Salary, "USD 150000–1000000.5 per-year-salary")
	})

	t.Run("bad slug doesn't lose good jobs", func(t *testing.T) {
		cs := []sites.Company{palantir[0], {Slug: "nope", Name: "Nope"}}
		jobs, err := sites.NewLever(ts.Client(), ts.URL, cs).Scrape(context.Background())

		attest.Error(t, err)
		attest.Equal(t, len(jobs), 3) // the non-tech job is kept; the Runner filters it
	})
}

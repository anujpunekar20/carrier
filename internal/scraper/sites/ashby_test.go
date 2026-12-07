package sites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

func TestAshby_Scrape(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/posting-api/job-board/linear" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		http.ServeFile(w, r, "testdata/ashby_jobs.json")
	}))
	defer ts.Close()

	linear := []sites.Company{{Slug: "linear", Name: "Linear"}}

	t.Run("parses listed tech jobs", func(t *testing.T) {
		// Fixture is real linear data, trimmed to 4 jobs; the last one (a tech
		// job) was edited by hand to isListed=false with compensation removed.
		jobs, err := sites.NewAshby(ts.Client(), ts.URL, linear).Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 3) // the non-tech job is kept; the Runner filters it
		attest.Equal(t, jobs[0].Title, "Senior / Staff Product Engineer")
		attest.Equal(t, jobs[1].Title, "Product Engineer")
		j := jobs[0]
		attest.Equal(t, j.Company, "Linear")
		attest.Equal(t, j.URL, "https://jobs.ashbyhq.com/linear/12f8f208-0b9c-4569-bb3d-41c8a197029e")
		attest.Equal(t, *j.Salary, "$240K – $320K • Offers Equity")
		attest.Equal(t, *jobs[1].Salary, "$174K – $245K • Offers Equity")
		attest.Equal(t, *j.Location, "North America")
		attest.Equal(t, *j.EmploymentType, "Full-time")
		attest.NotZero(t, j.PostedOn)
		attest.NotZero(t, j.Description)
	})

	t.Run("no compensation leaves salary nil", func(t *testing.T) {
		body := `{"jobs":[{"title":"Backend Engineer","jobUrl":"https://jobs.ashbyhq.com/linear/x",
			"location":"Remote","employmentType":"FullTime","publishedAt":"2026-03-04T02:08:44.483+00:00",
			"descriptionHtml":"<p>Build things</p>","isListed":true}]}`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		defer srv.Close()

		jobs, err := sites.NewAshby(srv.Client(), srv.URL, linear).Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 1)
		attest.Equal(t, jobs[0].Title, "Backend Engineer")
		attest.Zero(t, jobs[0].Salary)
	})

	t.Run("bad slug doesn't lose good jobs", func(t *testing.T) {
		cs := []sites.Company{linear[0], {Slug: "nope", Name: "Nope"}}
		jobs, err := sites.NewAshby(ts.Client(), ts.URL, cs).Scrape(context.Background())

		attest.Error(t, err)
		attest.Equal(t, len(jobs), 3) // the non-tech job is kept; the Runner filters it
	})
}

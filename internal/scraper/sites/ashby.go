package sites

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// ashbyEmploymentTypes maps Ashby's enum values to the wording Lever uses.
var ashbyEmploymentTypes = map[string]string{
	"FullTime":  "Full-time",
	"PartTime":  "Part-time",
	"Contract":  "Contract",
	"Intern":    "Internship",
	"Temporary": "Temporary",
}

// Ashby scrapes tech jobs from a list of companies' public Ashby job boards.
type Ashby struct {
	client    *http.Client
	baseURL   string
	companies []Company
}

// NewAshby creates an Ashby scraper.
func NewAshby(client *http.Client, baseURL string, companies []Company) *Ashby {
	return &Ashby{client: client, baseURL: baseURL, companies: companies}
}

// DefaultAshby returns a production-ready scraper.
func DefaultAshby() *Ashby {
	return NewAshby(&http.Client{Timeout: 30 * time.Second}, "https://api.ashbyhq.com", []Company{
		// India (verified 2026-12-07)
		{Slug: "sarvam", Name: "Sarvam AI"},
		{Slug: "tekion", Name: "Tekion"},
		{Slug: "atlan", Name: "Atlan"},
		{Slug: "openai", Name: "OpenAI"},
		{Slug: "notion", Name: "Notion"},
		{Slug: "linear", Name: "Linear"},
		{Slug: "ramp", Name: "Ramp"},
		{Slug: "supabase", Name: "Supabase"},
		{Slug: "posthog", Name: "PostHog"},
		{Slug: "replit", Name: "Replit"},
		{Slug: "sentry", Name: "Sentry"},
		{Slug: "zapier", Name: "Zapier"},
	})
}

func (a *Ashby) Name() string { return "ashby" }

type ashbyBoard struct {
	Jobs []struct {
		Title           string `json:"title"`
		JobURL          string `json:"jobUrl"`
		Location        string `json:"location"`
		EmploymentType  string `json:"employmentType"`
		PublishedAt     string `json:"publishedAt"`
		DescriptionHTML string `json:"descriptionHtml"`
		IsListed        bool   `json:"isListed"`
		Compensation    *struct {
			Summary string `json:"compensationTierSummary"`
		} `json:"compensation"`
	} `json:"jobs"`
}

func (a *Ashby) Scrape(ctx context.Context) ([]scraper.Job, error) {
	return scrapeCompanies(ctx, a.Name(), a.companies, a.fetch)
}

func (a *Ashby) fetch(ctx context.Context, c Company) ([]scraper.Job, error) {
	var board ashbyBoard
	if err := getJSON(ctx, a.client, fmt.Sprintf("%s/posting-api/job-board/%s?includeCompensation=true", a.baseURL, c.Slug), &board); err != nil {
		return nil, err
	}

	jobs := make([]scraper.Job, 0, len(board.Jobs))
	for i := range board.Jobs {
		p := &board.Jobs[i]
		if !p.IsListed || p.Title == "" || p.JobURL == "" {
			continue
		}
		j := scraper.Job{Title: p.Title, Company: c.Name, URL: p.JobURL}
		if p.Location != "" {
			j.Location = &p.Location
		}
		if p.EmploymentType != "" {
			et := p.EmploymentType
			if m, ok := ashbyEmploymentTypes[et]; ok {
				et = m
			}
			j.EmploymentType = &et
		}
		if t, err := time.Parse(time.RFC3339Nano, p.PublishedAt); err == nil {
			j.PostedOn = &t
		}
		if p.Compensation != nil && p.Compensation.Summary != "" {
			j.Salary = &p.Compensation.Summary
		}
		setDescription(&j, p.DescriptionHTML)
		jobs = append(jobs, j)
	}
	return jobs, nil
}

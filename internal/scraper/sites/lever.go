package sites

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// Lever scrapes tech jobs from a list of companies' public Lever postings.
type Lever struct {
	client    *http.Client
	baseURL   string
	companies []Company
}

// NewLever creates a Lever scraper.
func NewLever(client *http.Client, baseURL string, companies []Company) *Lever {
	return &Lever{client: client, baseURL: baseURL, companies: companies}
}

// DefaultLever returns a production-ready scraper.
func DefaultLever() *Lever {
	return NewLever(&http.Client{Timeout: 30 * time.Second}, "https://api.lever.co", []Company{
		// India (verified 2026-12-07)
		{Slug: "meesho", Name: "Meesho"},
		{Slug: "zeta", Name: "Zeta"},
		{Slug: "paytm", Name: "Paytm"},
		{Slug: "mindtickle", Name: "Mindtickle"},
		{Slug: "cred", Name: "CRED"},
		{Slug: "fampay", Name: "FamPay"},
		{Slug: "spotify", Name: "Spotify"},
		{Slug: "palantir", Name: "Palantir"},
		{Slug: "zoox", Name: "Zoox"},
		{Slug: "matchgroup", Name: "Match Group"},
		{Slug: "outreach", Name: "Outreach"},
		{Slug: "ro", Name: "Ro"},
	})
}

func (l *Lever) Name() string { return "lever" }

type leverPosting struct {
	Text       string `json:"text"`
	HostedURL  string `json:"hostedUrl"`
	CreatedAt  int64  `json:"createdAt"`
	Desc       string `json:"description"`
	Additional string `json:"additional"`
	Categories struct {
		Location   string `json:"location"`
		Commitment string `json:"commitment"`
	} `json:"categories"`
	Lists []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	SalaryRange *struct {
		Currency string  `json:"currency"`
		Interval string  `json:"interval"`
		Min      float64 `json:"min"`
		Max      float64 `json:"max"`
	} `json:"salaryRange"`
}

func (l *Lever) Scrape(ctx context.Context) ([]scraper.Job, error) {
	return scrapeCompanies(ctx, l.Name(), l.companies, l.fetch)
}

func (l *Lever) fetch(ctx context.Context, c Company) ([]scraper.Job, error) {
	var postings []leverPosting
	if err := getJSON(ctx, l.client, fmt.Sprintf("%s/v0/postings/%s?mode=json", l.baseURL, c.Slug), &postings); err != nil {
		return nil, err
	}

	jobs := make([]scraper.Job, 0, len(postings))
	for i := range postings {
		p := &postings[i]
		if p.Text == "" || p.HostedURL == "" {
			continue
		}
		j := scraper.Job{Title: p.Text, Company: c.Name, URL: p.HostedURL}
		if p.Categories.Location != "" {
			j.Location = &p.Categories.Location
		}
		if p.Categories.Commitment != "" {
			j.EmploymentType = &p.Categories.Commitment
		}
		if p.CreatedAt > 0 {
			t := time.UnixMilli(p.CreatedAt)
			j.PostedOn = &t
		}
		if s := p.SalaryRange; s != nil {
			sal := fmt.Sprintf(
				"%s %s–%s %s",
				s.Currency,
				strconv.FormatFloat(s.Min, 'f', -1, 64),
				strconv.FormatFloat(s.Max, 'f', -1, 64),
				s.Interval,
			)
			j.Salary = &sal
		}
		raw := p.Desc
		for _, li := range p.Lists {
			raw += "<h3>" + li.Text + "</h3><ul>" + li.Content + "</ul>"
		}
		setDescription(&j, raw+p.Additional)
		jobs = append(jobs, j)
	}
	return jobs, nil
}

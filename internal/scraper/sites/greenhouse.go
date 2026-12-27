package sites

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// Greenhouse scrapes tech jobs from a list of companies' public Greenhouse boards.
type Greenhouse struct {
	client    *http.Client
	baseURL   string
	companies []Company
}

// NewGreenhouse creates a Greenhouse scraper.
func NewGreenhouse(client *http.Client, baseURL string, companies []Company) *Greenhouse {
	return &Greenhouse{client: client, baseURL: baseURL, companies: companies}
}

// DefaultGreenhouse returns a production-ready scraper.
func DefaultGreenhouse() *Greenhouse {
	return NewGreenhouse(&http.Client{Timeout: 30 * time.Second}, "https://boards-api.greenhouse.io", []Company{
		// India engineering hubs (verified 2026-12-07)
		{"rubrik", "Rubrik"},
		{"purestorage", "Pure Storage"},
		{"zscaler", "Zscaler"},
		{"okta", "Okta"},
		{"highradius", "HighRadius"},
		{"inmobi", "InMobi"},
		{"truefoundry", "TrueFoundry"},
		{"netskope", "Netskope"},
		{"stripe", "Stripe"},
		{"airbnb", "Airbnb"},
		{"cloudflare", "Cloudflare"},
		{"datadog", "Datadog"},
		{"figma", "Figma"},
		{"discord", "Discord"},
		{"gitlab", "GitLab"},
		{"reddit", "Reddit"},
		{"dropbox", "Dropbox"},
		{"coinbase", "Coinbase"},
		{"robinhood", "Robinhood"},
		{"instacart", "Instacart"},
		{"mongodb", "MongoDB"},
		{"elastic", "Elastic"},
		{"twilio", "Twilio"},
		{"databricks", "Databricks"},
		{"anthropic", "Anthropic"},
		{"vercel", "Vercel"},
	})
}

func (g *Greenhouse) Name() string { return "greenhouse" }

type greenhouseResponse struct {
	Jobs []struct {
		Title          string `json:"title"`
		AbsoluteURL    string `json:"absolute_url"`
		FirstPublished string `json:"first_published"`
		Content        string `json:"content"`
		Location       struct {
			Name string `json:"name"`
		} `json:"location"`
	} `json:"jobs"`
}

func (g *Greenhouse) Scrape(ctx context.Context) ([]scraper.Job, error) {
	return scrapeCompanies(ctx, g.Name(), g.companies, g.fetch)
}

func (g *Greenhouse) fetch(ctx context.Context, c Company) ([]scraper.Job, error) {
	var resp greenhouseResponse
	if err := getJSON(ctx, g.client, fmt.Sprintf("%s/v1/boards/%s/jobs?content=true", g.baseURL, c.Slug), &resp); err != nil {
		return nil, err
	}

	jobs := make([]scraper.Job, 0, len(resp.Jobs))
	for i := range resp.Jobs {
		gj := &resp.Jobs[i]
		if gj.Title == "" || gj.AbsoluteURL == "" {
			continue
		}
		j := scraper.Job{Title: gj.Title, Company: c.Name, URL: gj.AbsoluteURL}
		if gj.Location.Name != "" && gj.Location.Name != "N/A" {
			j.Location = &gj.Location.Name
		}
		if t, err := time.Parse(time.RFC3339, gj.FirstPublished); err == nil {
			j.PostedOn = &t
		}
		setDescription(&j, html.UnescapeString(gj.Content))
		jobs = append(jobs, j)
	}
	return jobs, nil
}

package sites

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// WorkingNomads scrapes remote dev jobs from workingnomads.com via their public JSON API.
// Results are filtered to the "Development" category.
type WorkingNomads struct {
	client  *http.Client
	baseURL string
}

// NewWorkingNomads creates a WorkingNomads scraper.
func NewWorkingNomads(client *http.Client, baseURL string) *WorkingNomads {
	return &WorkingNomads{client: client, baseURL: baseURL}
}

// DefaultWorkingNomads returns a production-ready scraper.
func DefaultWorkingNomads() *WorkingNomads {
	return NewWorkingNomads(
		&http.Client{Timeout: 30 * time.Second},
		"https://www.workingnomads.com",
	)
}

func (w *WorkingNomads) Name() string { return "workingnomads" }

const workingnomadsPath = "/api/exposed_jobs/"

type workingnomadsJob struct {
	Title        string `json:"title"`
	CompanyName  string `json:"company_name"`
	URL          string `json:"url"`
	Location     string `json:"location"`
	Description  string `json:"description"`
	CategoryName string `json:"category_name"`
	PubDate      string `json:"pub_date"`
}

func (w *WorkingNomads) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := w.baseURL + workingnomadsPath

	var raw []workingnomadsJob
	if err := getJSON(ctx, w.client, url, &raw); err != nil {
		return nil, fmt.Errorf("fetch workingnomads jobs: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(raw))
	for i := range raw {
		wj := &raw[i]
		if wj.Title == "" || wj.CompanyName == "" || wj.URL == "" {
			continue
		}
		if wj.CategoryName != "Development" {
			continue
		}
		j := scraper.Job{
			Title:   wj.Title,
			Company: wj.CompanyName,
			URL:     wj.URL,
		}
		if wj.Location != "" {
			j.Location = &wj.Location
		}
		if wj.Description != "" {
			desc := stripHTML(wj.Description)
			j.Description = &desc
		}
		if wj.PubDate != "" {
			if t, err := time.Parse(time.RFC3339, wj.PubDate); err == nil {
				j.PostedOn = &t
			}
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

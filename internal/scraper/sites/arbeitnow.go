package sites

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// Arbeitnow scrapes remote tech jobs from arbeitnow.com via their public JSON API.
// Results are filtered to remote-only listings.
type Arbeitnow struct {
	client  *http.Client
	baseURL string
}

// NewArbeitnow creates an Arbeitnow scraper.
func NewArbeitnow(client *http.Client, baseURL string) *Arbeitnow {
	return &Arbeitnow{client: client, baseURL: baseURL}
}

// DefaultArbeitnow returns a production-ready scraper.
func DefaultArbeitnow() *Arbeitnow {
	return NewArbeitnow(
		&http.Client{Timeout: 30 * time.Second},
		"https://www.arbeitnow.com",
	)
}

func (a *Arbeitnow) Name() string { return "arbeitnow" }

const arbeitnowPath = "/api/job-board-api?page=1"

type arbeitnowJob struct {
	Title       string   `json:"title"`
	CompanyName string   `json:"company_name"`
	URL         string   `json:"url"`
	Location    string   `json:"location"`
	Remote      bool     `json:"remote"`
	JobTypes    []string `json:"job_types"`
	Description string   `json:"description"`
	CreatedAt   int64    `json:"created_at"`
}

type arbeitnowResponse struct {
	Data []arbeitnowJob `json:"data"`
}

func (a *Arbeitnow) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := a.baseURL + arbeitnowPath

	var resp arbeitnowResponse
	if err := getJSON(ctx, a.client, url, &resp); err != nil {
		return nil, fmt.Errorf("fetch arbeitnow jobs: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(resp.Data))
	for i := range resp.Data {
		aj := &resp.Data[i]
		if aj.Title == "" || aj.CompanyName == "" || aj.URL == "" {
			continue
		}
		if !aj.Remote {
			continue
		}
		j := scraper.Job{
			Title:   aj.Title,
			Company: aj.CompanyName,
			URL:     aj.URL,
		}
		if aj.Location != "" {
			j.Location = &aj.Location
		}
		if len(aj.JobTypes) > 0 {
			et := aj.JobTypes[0]
			j.EmploymentType = &et
		}
		if aj.Description != "" {
			desc := stripHTML(aj.Description)
			j.Description = &desc
		}
		if aj.CreatedAt > 0 {
			t := time.Unix(aj.CreatedAt, 0).UTC()
			j.PostedOn = &t
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

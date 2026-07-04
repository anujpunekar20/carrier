package sites

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// Remotive scrapes remote tech jobs from remotive.com via their public JSON API.
type Remotive struct {
	client  *http.Client
	baseURL string
}

// NewRemotive creates a Remotive scraper.
func NewRemotive(client *http.Client, baseURL string) *Remotive {
	return &Remotive{client: client, baseURL: baseURL}
}

// DefaultRemotive returns a production-ready scraper.
func DefaultRemotive() *Remotive {
	return NewRemotive(
		&http.Client{Timeout: 30 * time.Second},
		"https://remotive.com",
	)
}

const remotivePath = "/api/remote-jobs?category=software-dev"

func (r *Remotive) Name() string { return "remotive" }

type remotiveJob struct {
	Title           string `json:"title"`
	CompanyName     string `json:"company_name"`
	URL             string `json:"url"`
	Location        string `json:"candidate_required_location"`
	Salary          string `json:"salary"`
	JobType         string `json:"job_type"`
	Description     string `json:"description"`
	PublicationDate string `json:"publication_date"`
}

type remotiveResponse struct {
	Jobs []remotiveJob `json:"jobs"`
}

func (r *Remotive) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := r.baseURL + remotivePath

	var resp remotiveResponse
	if err := getJSON(ctx, r.client, url, &resp); err != nil {
		return nil, fmt.Errorf("fetch remotive jobs: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(resp.Jobs))
	for i := range resp.Jobs {
		rj := &resp.Jobs[i]
		if rj.Title == "" || rj.CompanyName == "" || rj.URL == "" {
			continue
		}
		j := scraper.Job{
			Title:   rj.Title,
			Company: rj.CompanyName,
			URL:     rj.URL,
		}
		if rj.Location != "" {
			j.Location = &rj.Location
		}
		if rj.Salary != "" {
			j.Salary = &rj.Salary
		}
		if rj.JobType != "" {
			j.EmploymentType = &rj.JobType
		}
		if rj.Description != "" {
			desc := stripHTML(rj.Description)
			j.Description = &desc
		}
		if rj.PublicationDate != "" {
			if t, err := time.Parse(time.RFC3339, rj.PublicationDate); err == nil {
				j.PostedOn = &t
			}
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

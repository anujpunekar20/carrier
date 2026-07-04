package sites

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// Jobicy scrapes remote jobs from jobicy.com via their public JSON API.
type Jobicy struct {
	client  *http.Client
	baseURL string
}

// NewJobicy creates a Jobicy scraper.
func NewJobicy(client *http.Client, baseURL string) *Jobicy {
	return &Jobicy{client: client, baseURL: baseURL}
}

// DefaultJobicy returns a production-ready scraper.
func DefaultJobicy() *Jobicy {
	return NewJobicy(
		&http.Client{Timeout: 30 * time.Second},
		"https://jobicy.com",
	)
}

const jobicyPath = "/api/v2/remote-jobs?count=50"

func (j *Jobicy) Name() string { return "jobicy" }

type jobicyJob struct {
	JobTitle    string   `json:"jobTitle"`
	CompanyName string   `json:"companyName"`
	JobURL      string   `json:"url"`
	JobRegion   string   `json:"jobRegion"`
	JobType     []string `json:"jobType"`
	JobExcerpt  string   `json:"jobExcerpt"`
	PubDate     string   `json:"pubDate"`
}

type jobicyResponse struct {
	Jobs []jobicyJob `json:"jobs"`
}

func (j *Jobicy) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := j.baseURL + jobicyPath

	var resp jobicyResponse
	if err := getJSON(ctx, j.client, url, &resp); err != nil {
		return nil, fmt.Errorf("fetch jobicy jobs: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(resp.Jobs))
	for _, jj := range resp.Jobs {
		if jj.JobTitle == "" || jj.CompanyName == "" || jj.JobURL == "" {
			continue
		}
		job := scraper.Job{
			Title:   jj.JobTitle,
			Company: jj.CompanyName,
			URL:     jj.JobURL,
		}
		if jj.JobRegion != "" {
			job.Location = &jj.JobRegion
		}
		if len(jj.JobType) > 0 {
			et := strings.Join(jj.JobType, ", ")
			job.EmploymentType = &et
		}
		if jj.JobExcerpt != "" {
			desc := stripHTML(jj.JobExcerpt)
			job.Description = &desc
		}
		if jj.PubDate != "" {
			if t, err := time.Parse("2006-01-02 15:04:05", jj.PubDate); err == nil {
				job.PostedOn = &t
			}
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

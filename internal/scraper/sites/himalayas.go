package sites

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// Himalayas scrapes remote jobs from himalayas.app via their public JSON API.
// The API is paginated; this scraper fetches the first page (50 jobs).
type Himalayas struct {
	client  *http.Client
	baseURL string
}

// NewHimalayas creates a Himalayas scraper.
func NewHimalayas(client *http.Client, baseURL string) *Himalayas {
	return &Himalayas{client: client, baseURL: baseURL}
}

// DefaultHimalayas returns a production-ready scraper.
func DefaultHimalayas() *Himalayas {
	return NewHimalayas(
		&http.Client{Timeout: 30 * time.Second},
		"https://himalayas.app",
	)
}

const himalayasPath = "/jobs/api?limit=50&offset=0"

func (h *Himalayas) Name() string { return "himalayas" }

type himalayasJob struct {
	Title       string   `json:"title"`
	CompanyName string   `json:"companyName"`
	JobURL      string   `json:"applicationLink"`
	Location    []string `json:"locationRestrictions"`
	JobType     string   `json:"jobType"`
	Description string   `json:"description"`
	PubDate     int64    `json:"pubDate"` // Unix timestamp
}

type himalayasResponse struct {
	Jobs []himalayasJob `json:"jobs"`
}

func (h *Himalayas) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := h.baseURL + himalayasPath

	var resp himalayasResponse
	if err := getJSON(ctx, h.client, url, &resp); err != nil {
		return nil, fmt.Errorf("fetch himalayas jobs: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(resp.Jobs))
	for _, hj := range resp.Jobs {
		if hj.Title == "" || hj.CompanyName == "" || hj.JobURL == "" {
			continue
		}
		j := scraper.Job{
			Title:   hj.Title,
			Company: hj.CompanyName,
			URL:     hj.JobURL,
		}
		if len(hj.Location) > 0 {
			loc := strings.Join(hj.Location, ", ")
			j.Location = &loc
		}
		if hj.JobType != "" {
			j.EmploymentType = &hj.JobType
		}
		if hj.Description != "" {
			desc := stripHTML(hj.Description)
			j.Description = &desc
		}
		if hj.PubDate > 0 {
			t := time.Unix(hj.PubDate, 0).UTC()
			j.PostedOn = &t
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

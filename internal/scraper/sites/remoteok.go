package sites

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// RemoteOK scrapes remote jobs from remoteok.com via their public JSON API.
// The first element of the response array is a legal disclaimer object, not a job — it is skipped.
type RemoteOK struct {
	client  *http.Client
	baseURL string
}

// NewRemoteOK creates a RemoteOK scraper.
func NewRemoteOK(client *http.Client, baseURL string) *RemoteOK {
	return &RemoteOK{client: client, baseURL: baseURL}
}

// DefaultRemoteOK returns a production-ready scraper.
func DefaultRemoteOK() *RemoteOK {
	return NewRemoteOK(
		&http.Client{Timeout: 30 * time.Second},
		"https://remoteok.com",
	)
}

const remoteOKPath = "/api"

func (r *RemoteOK) Name() string { return "remoteok" }

type remoteOKJob struct {
	Slug        string   `json:"slug"`
	Company     string   `json:"company"`
	Position    string   `json:"position"`
	URL         string   `json:"url"`
	Location    string   `json:"location"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Date        string   `json:"date"`
}

func (r *RemoteOK) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := r.baseURL + remoteOKPath

	// RemoteOK requires a User-Agent header or returns 403.
	var raw []remoteOKJob
	if err := getJSON(ctx, r.client, url, &raw,
		"User-Agent", "Mozilla/5.0 (compatible; carrier-scraper/1.0)",
	); err != nil {
		return nil, fmt.Errorf("fetch remoteok jobs: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(raw))
	for i := range raw {
		rj := &raw[i]
		// First element is always the disclaimer object (slug == ""), not a job.
		if i == 0 || rj.Position == "" || rj.Company == "" || rj.URL == "" {
			continue
		}
		j := scraper.Job{
			Title:   rj.Position,
			Company: rj.Company,
			URL:     rj.URL,
		}
		if rj.Location != "" {
			j.Location = &rj.Location
		}
		if rj.Description != "" {
			desc := stripHTML(rj.Description)
			j.Description = &desc
		}
		if rj.Date != "" {
			if t, err := time.Parse(time.RFC3339, rj.Date); err == nil {
				j.PostedOn = &t
			}
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

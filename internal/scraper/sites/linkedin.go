package sites

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/anujpunekar20/carrier/internal/scraper"
)

const (
	linkedinPagesPerRun = 3 // 10 jobs/page → 30 jobs per run
	linkedinPageSize    = 10
)

var linkedinSearchURL = "https://www.linkedin.com/jobs-guest/jobs/api/seeMoreJobPostings/search" +
	"?keywords=software+engineer&location=India&f_TPR=r604800&start=%d"

// LinkedIn scrapes Indian tech job listings from LinkedIn's public guest API.
// No authentication is required; results are filtered to the past 7 days.
type LinkedIn struct {
	client  *http.Client
	baseURL string
}

// NewLinkedIn creates a LinkedIn scraper.
// baseURL is the testability seam; production passes an empty string to use the default URL.
func NewLinkedIn(client *http.Client, baseURL string) *LinkedIn {
	return &LinkedIn{client: client, baseURL: baseURL}
}

// DefaultLinkedIn returns a production-ready scraper.
func DefaultLinkedIn() *LinkedIn {
	return NewLinkedIn(&http.Client{Timeout: 30 * time.Second}, "")
}

func (l *LinkedIn) Name() string { return "linkedin" }

func (l *LinkedIn) Scrape(ctx context.Context) ([]scraper.Job, error) {
	var jobs []scraper.Job
	for page := 0; page < linkedinPagesPerRun; page++ {
		start := page * linkedinPageSize
		batch, err := l.fetchPage(ctx, start)
		if err != nil {
			return jobs, fmt.Errorf("page start=%d: %w", start, err)
		}
		jobs = append(jobs, batch...)
		if len(batch) < linkedinPageSize {
			break // last page
		}
	}
	return jobs, nil
}

func (l *LinkedIn) fetchPage(ctx context.Context, start int) ([]scraper.Job, error) {
	var url string
	if l.baseURL != "" {
		url = fmt.Sprintf(l.baseURL+"?start=%d", start)
	} else {
		url = fmt.Sprintf(linkedinSearchURL, start)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; carrier-scraper/1.0)")

	resp, err := l.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	var jobs []scraper.Job
	doc.Find("li").Each(func(_ int, s *goquery.Selection) {
		title := strings.TrimSpace(s.Find(".base-search-card__title").Text())
		company := strings.TrimSpace(s.Find(".base-search-card__subtitle").Text())
		location := strings.TrimSpace(s.Find(".job-search-card__location").Text())
		jobURL, exists := s.Find("a[href*='/jobs/view/']").Attr("href")
		dateStr, _ := s.Find("time[datetime]").Attr("datetime")

		if title == "" || company == "" || !exists || jobURL == "" {
			return
		}

		// Strip query params from URL to get the canonical job URL.
		if idx := strings.Index(jobURL, "?"); idx != -1 {
			jobURL = jobURL[:idx]
		}

		j := scraper.Job{
			Title:   title,
			Company: company,
			URL:     jobURL,
		}
		if location != "" {
			j.Location = &location
		}
		if dateStr != "" {
			if t, err := time.Parse("2006-01-02", dateStr); err == nil {
				j.PostedOn = &t
			}
		}
		jobs = append(jobs, j)
	})

	return jobs, nil
}

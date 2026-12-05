package sites

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

// WeWorkRemotely scrapes job listings from weworkremotely.com.
type WeWorkRemotely struct {
	client  *http.Client
	baseURL string
}

// NewWeWorkRemotely creates a WeWorkRemotely scraper.
// baseURL is the testability seam: production uses "https://weworkremotely.com",
// tests point it at a local httptest.Server.
func NewWeWorkRemotely(client *http.Client, baseURL string) *WeWorkRemotely {
	return &WeWorkRemotely{client: client, baseURL: baseURL}
}

// DefaultWeWorkRemotely returns a production-ready scraper.
func DefaultWeWorkRemotely() *WeWorkRemotely {
	return NewWeWorkRemotely(
		&http.Client{Timeout: 30 * time.Second},
		"https://weworkremotely.com",
	)
}

func (w *WeWorkRemotely) Name() string { return "weworkremotely" }

// wwrFeed is the subset of the RSS feed we use. Each <item> carries the full
// job description, so no per-job page fetches are needed.
type wwrFeed struct {
	Items []struct {
		Title       string `xml:"title"` // "Company: Role"
		Region      string `xml:"region"`
		Description string `xml:"description"`
		PubDate     string `xml:"pubDate"`
		GUID        string `xml:"guid"` // canonical job URL (link has utm params)
	} `xml:"channel>item"`
}

func (w *WeWorkRemotely) Scrape(ctx context.Context) ([]scraper.Job, error) {
	url := w.baseURL + "/categories/remote-programming-jobs.rss"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; carrier-scraper/1.0)")

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	var feed wwrFeed
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("parse rss: %w", err)
	}

	jobs := make([]scraper.Job, 0, len(feed.Items))
	for _, it := range feed.Items {
		company, title, ok := strings.Cut(it.Title, ": ")
		company, title = strings.TrimSpace(company), strings.TrimSpace(title)
		if !ok || company == "" || title == "" || it.GUID == "" {
			continue // skip malformed items
		}
		j := scraper.Job{Title: title, Company: company, URL: strings.TrimSpace(it.GUID)}
		if r := strings.TrimSpace(it.Region); r != "" {
			j.Location = &r
		}
		if t, err := time.Parse(time.RFC1123Z, strings.TrimSpace(it.PubDate)); err == nil {
			j.PostedOn = &t
		}
		setDescription(&j, it.Description)
		jobs = append(jobs, j)
	}
	return jobs, nil
}

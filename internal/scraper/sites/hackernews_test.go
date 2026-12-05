package sites_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper/sites"
	"go.akshayshah.org/attest"
)

// hnFixture wires a test server that mimics the two Algolia API calls HackerNews makes.
func hnFixture(t *testing.T, storyID string, comments []map[string]any) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "search_by_date") {
			// first call: newest whoishiring stories (the sibling thread comes first)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"hits": []map[string]any{
					{"objectID": "88888", "title": "Ask HN: Who wants to be hired? (June 2026)", "author": "whoishiring"},
					{"objectID": storyID, "title": "Ask HN: Who is hiring? (June 2026)", "author": "whoishiring"},
				},
			})
			return
		}
		// second call: comments. Default parent_id to the story (top-level).
		for _, c := range comments {
			if _, ok := c["parent_id"]; !ok {
				c["parent_id"], _ = strconv.Atoi(storyID)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": comments})
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestHackerNews_Scrape(t *testing.T) {
	t.Run("parses well-formed comments", func(t *testing.T) {
		ts := hnFixture(t, "99999", []map[string]any{
			{
				"objectID":     "10001",
				"comment_text": "<p>Acme Corp | Software Engineer | Remote | Full-time</p><p>We are hiring engineers.</p>",
				"created_at":   "2026-06-01T12:00:00.000Z",
			},
			{
				"objectID":     "10002",
				"comment_text": "<p>Globex | Backend Developer | USA Only</p>",
				"created_at":   "2026-06-01T13:00:00.000Z",
			},
		})

		s := sites.NewHackerNews(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 2)

		attest.Equal(t, jobs[0].Company, "Acme Corp")
		attest.Equal(t, jobs[0].Title, "Software Engineer")
		attest.Equal(t, *jobs[0].Location, "Remote")
		attest.Equal(t, *jobs[0].EmploymentType, "Full-time")
		attest.Equal(t, jobs[0].URL, "https://news.ycombinator.com/item?id=10001")
		attest.True(t, jobs[0].PostedOn != nil)

		attest.Equal(t, jobs[1].Company, "Globex")
		attest.Equal(t, jobs[1].Title, "Backend Developer")
	})

	t.Run("real Algolia format: header line is not wrapped in <p>", func(t *testing.T) {
		ts := hnFixture(t, "99999", []map[string]any{{
			"objectID":     "10003",
			"comment_text": "Initech | Staff Engineer &amp; Lead | REMOTE (US)<p>We build TPS tools.<p>Apply: <a href=\"https://initech.example/jobs\">initech.example/jobs</a>",
			"created_at":   "2026-06-01T12:00:00.000Z",
		}})

		jobs, err := sites.NewHackerNews(ts.Client(), ts.URL).Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 1)
		attest.Equal(t, jobs[0].Company, "Initech")
		attest.Equal(t, jobs[0].Title, "Staff Engineer & Lead")
		attest.Equal(t, *jobs[0].Location, "REMOTE (US)")
		attest.Equal(t, *jobs[0].Description,
			"Initech | Staff Engineer & Lead | REMOTE (US)\n\nWe build TPS tools.\n\nApply: initech.example/jobs")
		attest.True(t, strings.Contains(*jobs[0].DescriptionHTML, `rel="nofollow noopener" target="_blank"`))
	})

	t.Run("skips replies and prose headers", func(t *testing.T) {
		ts := hnFixture(t, "99999", []map[string]any{
			{"objectID": "1", "parent_id": 10001, "comment_text": "Acme | Is this still open? | thanks"},
			{"objectID": "2", "comment_text": "Zocdoc is hiring in NYC and PHX. We are looking to hire across all functions of tech | On-Site"},
			{"objectID": "3", "comment_text": "Acme | Engineer | Remote"},
		})

		jobs, err := sites.NewHackerNews(ts.Client(), ts.URL).Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 1)
		attest.Equal(t, jobs[0].URL, "https://news.ycombinator.com/item?id=3")
	})

	t.Run("skips comments without pipe separator", func(t *testing.T) {
		ts := hnFixture(t, "99999", []map[string]any{
			{"objectID": "10001", "comment_text": "<p>This is a meta discussion comment.</p>", "created_at": ""},
			{"objectID": "10002", "comment_text": "<p>Acme | Engineer | Remote</p>", "created_at": ""},
		})

		s := sites.NewHackerNews(ts.Client(), ts.URL)
		jobs, err := s.Scrape(context.Background())

		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 1) // only the pipe-formatted one
	})

	t.Run("non-200 from Algolia returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer ts.Close()

		s := sites.NewHackerNews(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})

	t.Run("no hiring post found returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"hits": []any{}})
		}))
		defer ts.Close()

		s := sites.NewHackerNews(ts.Client(), ts.URL)
		_, err := s.Scrape(context.Background())

		attest.Error(t, err)
	})
}

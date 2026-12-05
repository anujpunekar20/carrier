package sites

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anujpunekar20/carrier/internal/scraper"
)

const (
	hnItemBase        = "https://news.ycombinator.com/item?id="
	hnHiringAuthor    = "whoishiring"
	hnHiringTitleFrag = "Who is hiring"
)

var (
	// search_by_date (newest first) — plain /search ranks by relevance and picks
	// years-old popular threads. author_whoishiring narrows to the official posts.
	hnStorySearchPath = "/api/v1/search_by_date?tags=story,author_whoishiring&hitsPerPage=10"
	hnCommentsPathFmt = "/api/v1/search?tags=comment,story_%s&hitsPerPage=1000"
)

// HackerNews scrapes the monthly "Ask HN: Who is hiring?" thread
// via the Algolia HN search API (JSON — no HTML scraping of HN itself).
type HackerNews struct {
	client      *http.Client
	algoliaBase string
}

// NewHackerNews creates a HackerNews scraper.
// algoliaBase is the testability seam: production uses "https://hn.algolia.com",
// tests point it at a local httptest.Server.
func NewHackerNews(client *http.Client, algoliaBase string) *HackerNews {
	return &HackerNews{client: client, algoliaBase: algoliaBase}
}

// DefaultHackerNews returns a production-ready scraper.
func DefaultHackerNews() *HackerNews {
	return NewHackerNews(
		&http.Client{Timeout: 30 * time.Second},
		"https://hn.algolia.com",
	)
}

func (h *HackerNews) Name() string { return "hackernews" }

func (h *HackerNews) Scrape(ctx context.Context) ([]scraper.Job, error) {
	storyID, err := h.latestHiringPostID(ctx)
	if err != nil {
		return nil, fmt.Errorf("find hiring post: %w", err)
	}

	comments, err := h.fetchComments(ctx, storyID)
	if err != nil {
		return nil, fmt.Errorf("fetch comments for story %s: %w", storyID, err)
	}

	var jobs []scraper.Job
	for _, c := range comments {
		if strconv.Itoa(c.ParentID) != storyID {
			continue // replies to job posts, not job posts
		}
		j, ok := parseHNComment(c)
		if !ok {
			continue
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

// algoliaStoryHit is the shape of a hit from the Algolia stories search.
type algoliaStoryHit struct {
	ObjectID string `json:"objectID"`
	Title    string `json:"title"`
	Author   string `json:"author"`
}

// algoliaCommentHit is the shape of a hit from the Algolia comments search.
type algoliaCommentHit struct {
	ObjectID    string `json:"objectID"`
	CommentText string `json:"comment_text"`
	CreatedAt   string `json:"created_at"`
	ParentID    int    `json:"parent_id"`
}

type algoliaSearchResult[T any] struct {
	Hits []T `json:"hits"`
}

func (h *HackerNews) latestHiringPostID(ctx context.Context) (string, error) {
	url := h.algoliaBase + hnStorySearchPath

	var result algoliaSearchResult[algoliaStoryHit]
	if err := getJSON(ctx, h.client, url, &result); err != nil {
		return "", err
	}
	for _, hit := range result.Hits {
		if hit.Author == hnHiringAuthor && strings.Contains(hit.Title, hnHiringTitleFrag) {
			return hit.ObjectID, nil
		}
	}
	return "", fmt.Errorf("no hiring post found")
}

func (h *HackerNews) fetchComments(ctx context.Context, storyID string) ([]algoliaCommentHit, error) {
	url := fmt.Sprintf(h.algoliaBase+hnCommentsPathFmt, storyID)

	var result algoliaSearchResult[algoliaCommentHit]
	if err := getJSON(ctx, h.client, url, &result); err != nil {
		return nil, err
	}
	return result.Hits, nil
}

// parseHNComment attempts to extract a job from a raw HN comment.
// Returns (job, false) if the comment doesn't look like a job posting.
//
// Convention: first line of the comment is "Company | Role | Location | Type"
// (pipe-separated). Comments without at least one pipe are skipped — they are
// almost always meta-discussion, not job postings.
func parseHNComment(c algoliaCommentHit) (scraper.Job, bool) {
	if c.CommentText == "" {
		return scraper.Job{}, false
	}

	// comment_text is HTML. The header line ("Company | Role | …") is NOT wrapped
	// in <p> — only later paragraphs are — so take the first line of the
	// cleaned text rather than the first <p>.
	text, safeHTML := cleanDescription(c.CommentText)
	if text == "" {
		return scraper.Job{}, false
	}
	firstLine, _, _ := strings.Cut(text, "\n")
	parts := strings.Split(firstLine, "|")
	if len(parts) < 2 {
		return scraper.Job{}, false // no pipe separator → not a job posting
	}

	company := strings.TrimSpace(parts[0])
	title := strings.TrimSpace(parts[1])
	// ponytail: length cap is a heuristic — a 60+ char "company" is a prose
	// sentence ("We're hiring in NYC and…"), not a name. An LLM extractor could
	// salvage those posts later.
	if company == "" || title == "" || len(company) > 60 {
		return scraper.Job{}, false
	}

	jobURL := hnItemBase + c.ObjectID
	j := scraper.Job{
		Title:           title,
		Company:         company,
		URL:             jobURL,
		Description:     &text,
		DescriptionHTML: &safeHTML,
	}

	if len(parts) >= 3 {
		loc := strings.TrimSpace(parts[2])
		if loc != "" {
			j.Location = &loc
		}
	}

	if len(parts) >= 4 {
		et := strings.TrimSpace(parts[3])
		if et != "" {
			j.EmploymentType = &et
		}
	}

	if c.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339, c.CreatedAt); err == nil {
			j.PostedOn = &t
		}
	}

	return j, true
}

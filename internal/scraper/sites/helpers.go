package sites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anujpunekar20/carrier/internal/scraper"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

// getJSON fetches url with client, decoding the JSON body into v.
// Extra headers are applied as key/value pairs (must be even-length).
func getJSON(ctx context.Context, client *http.Client, url string, v any, headers ...string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("decode json: %w", err)
	}
	return nil
}

// sanitizer allows formatting tags (p, ul/li, strong, a, h1-h6, …) and strips
// scripts, event handlers and styles. Links get rel="nofollow" and open in a
// new tab.
var sanitizer = bluemonday.UGCPolicy().AddTargetBlankToFullyQualifiedLinks(true)

// blockTags break the text flow: they get blank lines around them in the plain
// text version so paragraphs and list items don't run together.
var blockTags = map[string]bool{
	"p": true, "div": true, "ul": true, "ol": true, "table": true, "tr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"section": true, "article": true, "blockquote": true, "pre": true, "hr": true,
}

var (
	spaceRun   = regexp.MustCompile(`[ \t\r\f\v]+`)
	newlineRun = regexp.MustCompile(`\n{3,}`)
	// looksHTML spots real markup, so plain text like "<5 years" isn't parsed as a tag.
	looksHTML = regexp.MustCompile(`(?i)</?(p|br|div|span|ul|ol|li|h[1-6]|strong|b|em|i|a|img|table|tr|td)\b[^>]*>`)
	// image matches an image, with the link around it if that holds nothing else.
	// Only for the sanitizer's output, where a > inside an attribute is escaped.
	image = regexp.MustCompile(`<a [^>]*>\s*(<img [^>]*>\s*)+</a>|<img [^>]*>`)
)

// cleanDescription turns a raw job description (HTML or plain text) into
// sanitized HTML for display and structured plain text for search/matching.
// Returns ("", "") for blank input.
func cleanDescription(raw string) (text, safeHTML string) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\x00", "")) // Postgres refuses NUL
	if raw == "" {
		return "", ""
	}
	if !looksHTML.MatchString(raw) {
		// Plain text: keep its line breaks, wrap paragraphs for display.
		text = tidyText(raw)
		paras := strings.Split(text, "\n\n")
		for i, p := range paras {
			paras[i] = "<p>" + strings.ReplaceAll(html.EscapeString(p), "\n", "<br>") + "</p>"
		}
		return text, strings.Join(paras, "")
	}

	// Images would tell other sites who reads what. UGCPolicy can't be told to drop them.
	safeHTML = strings.TrimSpace(image.ReplaceAllString(sanitizer.Sanitize(raw), " "))
	root, err := html.Parse(strings.NewReader(safeHTML))
	if err != nil {
		return tidyText(raw), safeHTML
	}
	var b strings.Builder
	writeText(&b, root)
	return tidyText(b.String()), safeHTML
}

func writeText(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(strings.ReplaceAll(n.Data, "\n", " "))
		return
	case html.ElementNode:
		switch {
		case n.Data == "br":
			b.WriteString("\n")
		case n.Data == "li":
			b.WriteString("\n- ")
		case blockTags[n.Data]:
			b.WriteString("\n\n")
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeText(b, c)
	}
	if n.Type == html.ElementNode && blockTags[n.Data] {
		b.WriteString("\n\n")
	}
}

// tidyText collapses runs of spaces, trims each line, and caps blank lines at one.
func tidyText(s string) string {
	lines := strings.Split(spaceRun.ReplaceAllString(s, " "), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.TrimSpace(newlineRun.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

// fixMojibake repairs UTF-8 text that was decoded as Latin-1 and re-encoded
// ("â\u0080\u0094" instead of "—"), which Remote OK's API returns. It only
// rewrites when every rune fits in a byte AND those bytes form valid UTF-8, so
// correct text (including real Latin-1 like "café") is returned unchanged.
func fixMojibake(s string) string {
	if !strings.ContainsAny(s, "ÃÂâ") {
		return s
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xFF {
			return s // has real non-Latin-1 chars → not uniformly double-encoded
		}
		b = append(b, byte(r))
	}
	if !utf8.Valid(b) {
		return s
	}
	return string(b)
}

// setDescription fills both description fields on j from a raw description.
// Leaves them nil when raw is blank.
func setDescription(j *scraper.Job, raw string) {
	text, safe := cleanDescription(raw)
	if text == "" {
		return
	}
	j.Description, j.DescriptionHTML = &text, &safe
}

// Company is one ATS board: Slug is the board id in the ATS URL, Name the display name.
type Company struct{ Slug, Name string }

// scrapeCompanies runs fetch for each company sequentially. A failing company is skipped and reported in the joined error; the
// jobs from the others are still returned.
func scrapeCompanies(
	ctx context.Context,
	source string,
	companies []Company,
	fetch func(context.Context, Company) ([]scraper.Job, error),
) ([]scraper.Job, error) {
	var jobs []scraper.Job
	var errs []error
	for _, c := range companies {
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
		got, err := fetch(ctx, c)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", source, c.Slug, err))
			continue
		}
		jobs = append(jobs, got...)
	}
	return jobs, errors.Join(errs...)
}

// parseTime tries the date layouts job APIs use and returns nil if none match.
func parseTime(s string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}

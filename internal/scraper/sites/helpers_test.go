package sites

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/scraper"
	"go.akshayshah.org/attest"
)

func TestCleanDescription(t *testing.T) {
	cases := []struct {
		name, raw, wantText, wantHTML string
	}{
		{
			name:     "blank",
			raw:      "  \n ",
			wantText: "", wantHTML: "",
		},
		{
			name:     "list items stay separate (the old GoSQL bug)",
			raw:      "<p>Skills:</p><ul><li>Go</li><li>SQL</li></ul>",
			wantText: "Skills:\n\n- Go\n- SQL",
			wantHTML: "<p>Skills:</p><ul><li>Go</li><li>SQL</li></ul>",
		},
		{
			name:     "headings and br",
			raw:      "<h3>About</h3>line one<br>line two",
			wantText: "About\n\nline one\nline two",
			wantHTML: "<h3>About</h3>line one<br>line two",
		},
		{
			name:     "scripts, styles and handlers are stripped",
			raw:      `<p onclick="x()">Hi</p><script>alert(1)</script><style>p{}</style>`,
			wantText: "Hi",
			wantHTML: "<p>Hi</p>",
		},
		{
			name:     "entities decoded in text, whitespace collapsed",
			raw:      "<p>R&amp;D   team\n  rocks</p>",
			wantText: "R&D team rocks",
			wantHTML: "<p>R&amp;D   team\n  rocks</p>",
		},
		{
			name:     "plain text keeps paragraphs and is escaped for html",
			raw:      "Line <one\n\n\n\nPara two\nsame para",
			wantText: "Line <one\n\nPara two\nsame para",
			wantHTML: "<p>Line &lt;one</p><p>Para two<br>same para</p>",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text, html := cleanDescription(c.raw)
			attest.Equal(t, text, c.wantText)
			attest.Equal(t, html, c.wantHTML)
		})
	}
}

func TestCleanDescription_ExternalLinksAreSafe(t *testing.T) {
	_, html := cleanDescription(`<a href="https://x.com">x</a><a href="javascript:alert(1)">y</a>`)
	attest.Equal(t, html, `<a href="https://x.com" rel="nofollow noopener" target="_blank">x</a>y`)
}

func TestFixMojibake(t *testing.T) {
	cases := map[string]string{
		"the platform \u00e2\u0080\u0094 for deals": "the platform — for deals", // double-encoded em dash
		"Dipish\u00c2\u00a0(Harvard)":               "Dipish\u00a0(Harvard)",    // double-encoded nbsp
		"café":                                      "café",                     // real Latin-1, untouched
		"already fine — ok":                         "already fine — ok",        // correct UTF-8, untouched
		"plain ascii":                               "plain ascii",
	}
	for in, want := range cases {
		attest.Equal(t, fixMojibake(in), want, attest.Sprint(in))
	}
}

func TestIsTechRole(t *testing.T) {
	cases := map[string]bool{
		"Senior Software Engineer": true, "Data Engineer": true, "Engineering Manager, Payments": true,
		"ML Researcher": true, "AI Engineer": true, "iOS Developer": true, "Site Reliability Engineer (SRE)": true,
		"Security Engineer": true, "Full-Stack Developer": true, "DevOps Engineer": true,
		"Sales Engineer": false, "Solutions Engineer": false, "Customer Support Engineer": false,
		"Account Executive": false, "Technical Recruiter": false, "Email Marketing Manager": false,
		"Maintenance Technician": false, "": false,
		"Supply Chain Delivery Manager, Data Center Power & Cooling OFE": false, "Sr. MarTech Platform Strategist, Integrated Programs": false,
		"Manager, Field Engineering (Greater China)": false, "Docs Lead, Platform": false,
		"Community Engagement Manager, Data Centers (Ohio)": false, "Director, Infrastructure Lease Accounting": false,
		"AI Outcomes Manager": false, "Security Risk & Compliance Lead": false,
		"Commercial Legal Specialist, Technical AI Implementation": false,
	}
	for title, want := range cases {
		attest.Equal(t, isTechRole(title), want, attest.Sprintf("%q", title))
	}
}

func TestScrapeCompanies(t *testing.T) {
	fetch := func(_ context.Context, c Company) ([]scraper.Job, error) {
		if c.Slug == "bad" {
			return nil, errors.New("unexpected status 404")
		}
		return []scraper.Job{
			{Title: "Backend Engineer", Company: c.Name, URL: "u/" + c.Slug},
			{Title: "Account Executive", Company: c.Name, URL: "u2/" + c.Slug},
		}, nil
	}
	t.Run("PartialFailure", func(t *testing.T) {
		jobs, err := scrapeCompanies(context.Background(), "greenhouse",
			[]Company{{Slug: "good", Name: "Good"}, {Slug: "bad", Name: "Bad"}}, fetch)
		attest.Equal(t, len(jobs), 1) // non-tech filtered, bad company skipped
		attest.Equal(t, jobs[0].URL, "u/good")
		attest.Error(t, err)
		attest.True(t, strings.Contains(err.Error(), "greenhouse/bad"))
	})
	t.Run("AllOK", func(t *testing.T) {
		jobs, err := scrapeCompanies(context.Background(), "greenhouse",
			[]Company{{Slug: "good", Name: "Good"}}, fetch)
		attest.Ok(t, err)
		attest.Equal(t, len(jobs), 1)
	})
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		calls := 0
		jobs, err := scrapeCompanies(ctx, "greenhouse",
			[]Company{{Slug: "a"}, {Slug: "b"}, {Slug: "c"}},
			func(context.Context, Company) ([]scraper.Job, error) { calls++; return nil, nil })
		attest.Equal(t, calls, 0)
		attest.Equal(t, len(jobs), 0)
		attest.True(t, errors.Is(err, context.Canceled), attest.Sprint("want context.Canceled"))
	})
}

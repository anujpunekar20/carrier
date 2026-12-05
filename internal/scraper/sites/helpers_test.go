package sites

import (
	"testing"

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

# ATS-API Scrapers Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `greenhouse`, `lever` and `ashby` scrapers that pull tech roles from a hard-coded list of companies through each ATS's public job-board API.

**Architecture:** Three new `scraper.Scraper` implementations in `internal/scraper/sites/`, following the `remotive.go` pattern. A shared helper loops over the companies, keeps only tech titles, and collects per-company errors without dropping the other companies' jobs. Registered in `cmd/scraper/main.go`; no change to the Runner, the schema or the services.

**Tech Stack:** Go 1.25 stdlib (`net/http`, `encoding/json`, `html`, `errors`, `regexp`), existing `getJSON` / `setDescription`, `attest` + `httptest` for tests.

**Spec:** `docs/superpowers/specs/2026-12-06-ats-scrapers-design.md`

## Global Constraints

- Source names exactly `greenhouse`, `lever`, `ashby` (lowercase, stable).
- Descriptions only through `setDescription(&j, raw)`; never store raw HTML.
- Fixtures are **trimmed real API responses** saved in `internal/scraper/sites/testdata/`, never hand-written.
- No new dependencies.
- Company lists (verified 2026-12-06):
  - Greenhouse: stripe, airbnb, cloudflare, datadog, figma, discord, gitlab, reddit, dropbox, coinbase, robinhood, instacart, mongodb, elastic, twilio, databricks, anthropic, vercel
  - Lever: spotify, palantir, zoox, matchgroup, outreach, ro
  - Ashby: openai, notion, linear, ramp, supabase, posthog, replit, sentry, zapier
- Git: work on branch `feature/ats-scrapers`. **No `git commit` / `git push` without the user's explicit approval** (CLAUDE.md). Run `make check` before asking to commit.
- **Implementation call (differs from the spec):** the stored company name is always the configured `Company.Name`, for all three ATSs including Greenhouse. This keeps names consistent ("Stripe", not whatever `company_name` says).

## Review Focus

1. **One company's slug starts returning 404** → the other companies' jobs are still returned, and the error names `source/slug`. (Task 1 test `PartialFailure`.)
2. **Greenhouse `content` is entity-escaped** (`&lt;p&gt;`) → the stored description contains no `&lt;` and no literal `<p>`. (Task 2 assertion.)
3. **Lever `createdAt` is Unix *milliseconds*** → `PostedOn` lands in 2026, not year ~58000. (Task 3 assertion on the year.)
4. **Ashby job with no `compensation`, or `isListed: false`** → `Salary` is nil, and unlisted jobs are skipped. (Task 4 assertions.)
5. **Lookalike titles** ("Sales Engineer", "Customer Support Engineer", "Email Marketing", "Maintenance Technician") → not tech, while "Engineering Manager", "ML Researcher" and "iOS Developer" are. (Task 1 table.)

---

### Task 1: Shared ATS helpers

**Files:**
- Modify: `internal/scraper/sites/helpers.go` (append)
- Test: `internal/scraper/sites/helpers_test.go` (append; package `sites`)

**Interfaces:**
- Produces:
  - `type Company struct { Slug, Name string }`
  - `func isTechRole(title string) bool`
  - `func scrapeCompanies(ctx context.Context, source string, companies []Company, fetch func(context.Context, Company) ([]scraper.Job, error)) ([]scraper.Job, error)`

- [ ] **Step 1: Create the branch**: `git checkout -b feature/ats-scrapers` (from an up-to-date `main`).

- [ ] **Step 2: Write the failing tests**

```go
func TestIsTechRole(t *testing.T) {
	cases := map[string]bool{
		"Senior Software Engineer": true, "Data Engineer": true, "Engineering Manager, Payments": true,
		"ML Researcher": true, "AI Engineer": true, "iOS Developer": true, "Site Reliability Engineer (SRE)": true,
		"Security Engineer": true, "Full-Stack Developer": true, "DevOps Engineer": true,
		"Sales Engineer": false, "Solutions Engineer": false, "Customer Support Engineer": false,
		"Account Executive": false, "Technical Recruiter": false, "Email Marketing Manager": false,
		"Maintenance Technician": false, "": false,
	}
	for title, want := range cases {
		attest.Equal(t, isTechRole(title), want, attest.Sprintf("%q", title))
	}
}

func TestScrapeCompanies(t *testing.T) {
	t.Run("PartialFailure", func(t *testing.T) {
		fetch := func(_ context.Context, c Company) ([]scraper.Job, error) {
			if c.Slug == "bad" { return nil, errors.New("unexpected status 404") }
			return []scraper.Job{{Title: "Backend Engineer", Company: c.Name, URL: "u/" + c.Slug},
				{Title: "Account Executive", Company: c.Name, URL: "u2/" + c.Slug}}, nil
		}
		jobs, err := scrapeCompanies(context.Background(), "greenhouse",
			[]Company{{"good", "Good"}, {"bad", "Bad"}}, fetch)
		attest.Equal(t, len(jobs), 1)                // non-tech filtered, bad company skipped
		attest.Equal(t, jobs[0].URL, "u/good")
		attest.Error(t, err)
		attest.True(t, strings.Contains(err.Error(), "greenhouse/bad"))
	})
	t.Run("AllOK", func(t *testing.T) { /* same fetch, only "good" → err is nil, 1 job */ })
}
```

- [ ] **Step 3: Run and confirm they fail**: `go test ./internal/scraper/sites/ -run 'TestIsTechRole|TestScrapeCompanies'` → FAIL (undefined: isTechRole).

- [ ] **Step 4: Implement in `helpers.go`**
  - `isTechRole`: two package-level case-insensitive regexes with `\b` word boundaries. The exclude list is checked first: `sales|solutions|account|recruit\w*|marketing|customer|support`. Then the include list: `engineer\w*|developer|software|sre|devops|data|machine learning|ml|ai|security|infrastructure|platform|front-?end|back-?end|full-?stack|mobile|ios|android|qa`.
  - `scrapeCompanies`: loop over the companies **sequentially** (33 requests per run is nothing; this is polite to the APIs). On a fetch error, append `fmt.Errorf("%s/%s: %w", source, c.Slug, err)` and continue. Keep only jobs where `isTechRole(j.Title)`. Return `errors.Join(errs...)`, which is nil when there are no errors.

- [ ] **Step 5: Run and confirm they pass**: same command → PASS. Tune the regexes if a table case fails; don't change the table.

---

### Task 2: Greenhouse scraper

**Files:**
- Create: `internal/scraper/sites/greenhouse.go`, `internal/scraper/sites/greenhouse_test.go` (package `sites_test`)
- Create: `internal/scraper/sites/testdata/greenhouse_jobs.json`

**Interfaces:**
- Consumes: `Company`, `scrapeCompanies` (Task 1)
- Produces: `NewGreenhouse(client *http.Client, baseURL string, companies []Company) *Greenhouse`, `DefaultGreenhouse() *Greenhouse` (base `https://boards-api.greenhouse.io`), `Name() == "greenhouse"`

- [ ] **Step 1: Build the fixture from a real response.** Fetch `https://boards-api.greenhouse.io/v1/boards/stripe/jobs?content=true`. Keep `{"jobs":[...]}` with exactly 3 jobs (2 with tech titles, 1 non-tech), and keep only the fields `title, absolute_url, location, first_published, content`. Leave `content` **escaped exactly as received**.

- [ ] **Step 2: Write the failing test** `TestGreenhouse_Scrape`, with an `httptest` server that serves the fixture at `/v1/boards/stripe/jobs` and a 404 for any other path:
  - `"parses tech jobs"`: companies `[{stripe, Stripe}]` → 2 jobs. For `jobs[0]`: `Company == "Stripe"`, `URL` = fixture `absolute_url`, `*Location` = fixture `location.name`, `PostedOn.Year() == 2026` (or the fixture's year), `Description` non-nil, `!strings.Contains(*Description, "&lt;")`, `!strings.Contains(*Description, "<")`, `strings.Contains(*DescriptionHTML, "<")`.
  - `"bad slug doesn't lose good jobs"`: companies `[{stripe, Stripe}, {nope, Nope}]` → 2 jobs, `err != nil`.

- [ ] **Step 3: Run it and confirm it fails**: `go test ./internal/scraper/sites/ -run TestGreenhouse` → FAIL.

- [ ] **Step 4: Implement `greenhouse.go`.** `Scrape` calls `scrapeCompanies(ctx, g.Name(), g.companies, g.fetch)`. `fetch` calls `getJSON` on `{base}/v1/boards/{slug}/jobs?content=true`, skips rows with an empty title or URL, and calls `setDescription(&j, html.UnescapeString(content))`. `first_published` is parsed with `time.RFC3339`, and the field is left nil if parsing fails. `DefaultGreenhouse` holds the 18 companies from Global Constraints, with display names (for example `{"mongodb", "MongoDB"}`).

- [ ] **Step 5: Run it and confirm it passes.**

---

### Task 3: Lever scraper

**Files:** Create `lever.go`, `lever_test.go`, `testdata/lever_jobs.json` (same folders as Task 2)

**Interfaces:**
- Consumes: Task 1
- Produces: `NewLever(client, baseURL, companies)`, `DefaultLever()` (base `https://api.lever.co`), `Name() == "lever"`

- [ ] **Step 1: Fixture.** From `https://api.lever.co/v0/postings/palantir?mode=json`, keep 3 postings (2 tech, 1 non-tech), and make sure at least one has non-empty `lists`. Keep the fields `text, hostedUrl, categories, createdAt, description, lists, additional, salaryRange` (when present). The response is a top-level **array**.

- [ ] **Step 2: Failing test** `TestLever_Scrape`, served at `/v0/postings/palantir`:
  - 2 jobs; `Company == "Palantir"`; `Title` = fixture `text`; `URL` = `hostedUrl`; `*Location` = `categories.location`; `*EmploymentType` = `categories.commitment`; `PostedOn.Year() == 2026` (the `createdAt` value is in **milliseconds**).
  - The plain-text description contains the `text` heading of the first `lists` entry (this proves the lists were stitched in).
  - Bad-slug subtest, as in Task 2.

- [ ] **Step 3: Run and confirm it fails.**

- [ ] **Step 4: Implement `lever.go`.** The raw description is `description`, then for each list `"<h3>"+text+"</h3><ul>"+content+"</ul>"`, then `additional`, passed to `setDescription`. `PostedOn = time.UnixMilli(createdAt)` when the value is > 0. When `salaryRange` is present, `Salary` = `fmt.Sprintf("%s %d–%d %s", currency, min, max, interval)`. `DefaultLever` holds the 6 companies.

- [ ] **Step 5: Run and confirm it passes.**

---

### Task 4: Ashby scraper

**Files:** Create `ashby.go`, `ashby_test.go`, `testdata/ashby_jobs.json`

**Interfaces:**
- Consumes: Task 1
- Produces: `NewAshby(client, baseURL, companies)`, `DefaultAshby()` (base `https://api.ashbyhq.com`), `Name() == "ashby"`

- [ ] **Step 1: Fixture.** From `https://api.ashbyhq.com/posting-api/job-board/linear?includeCompensation=true`, keep `{"jobs":[...]}` with 4 jobs: 2 tech jobs that have `compensation.compensationTierSummary`, 1 non-tech job, and 1 tech job edited to `"isListed": false` with its `compensation` removed. The edit is noted in the test. Keep the fields `title, jobUrl, location, employmentType, publishedAt, descriptionHtml, isListed, compensation`.

- [ ] **Step 2: Failing test** `TestAshby_Scrape`, served at `/posting-api/job-board/linear`:
  - 2 jobs (the non-tech job and the unlisted job are both skipped); `Company == "Linear"`; `*Salary` = the fixture's tier summary; `*EmploymentType` = fixture `employmentType`; `PostedOn` non-nil.
  - Bad-slug subtest.
  - Plus: a second inline fixture with one listed tech job and no `compensation` key → `Salary == nil`.

- [ ] **Step 3: Run and confirm it fails.**

- [ ] **Step 4: Implement `ashby.go`.** Use the query `?includeCompensation=true`. `compensation` is a pointer struct, so the field can be absent. Skip jobs where `!isListed`. `publishedAt` is parsed with `time.RFC3339Nano`. `DefaultAshby` holds the 9 companies.

- [ ] **Step 5: Run and confirm it passes.**

---

### Task 5: Wire up, verify live, document

**Files:**
- Modify: `cmd/scraper/main.go` (runner list)
- Modify: `CLAUDE.md` (Scraper Sites + project structure), `NOTES.md` (Phase log). Both are git-excluded and local-only.

- [ ] **Step 1: Register the scrapers**: add `sites.DefaultGreenhouse(), sites.DefaultLever(), sites.DefaultAshby()` to `scraper.NewRunner(...)`.

- [ ] **Step 2: `make check`** → fmt, lint and tests all pass with 0 lint issues.

- [ ] **Step 3: Live run against a throwaway Postgres** (not the dev DB):
  `docker run -d --rm --name carrier-ats-pg -e POSTGRES_USER=anuj -e POSTGRES_PASSWORD=password -e POSTGRES_DB=carrier -p 55432:5432 postgres:16`, then `DB_PORT=55432 go run ./cmd/scraper/`.
  Expected: log lines for the 3 new sources with created > 0, and no per-company errors.
  Spot-check: `SELECT source, count(*) FROM jobs GROUP BY source;` and a sample of 30 random ATS titles. If clearly non-tech titles make up more than ~10% of the sample, tune the `isTechRole` lists and add those titles to the Task 1 table.
  Run the scraper again → the new sources show `created=0`. Then `docker stop carrier-ats-pg`.

- [ ] **Step 4: Docs**: CLAUDE.md: add Greenhouse, Lever and Ashby under "Feasible", move Hiring.cafe to "Not feasible (Cloudflare blocks all automated access)", and list the new files in Project Structure. NOTES.md: add a phase log entry (what was built, the counts from the live run, the filter tuning, and why title keywords were chosen).

- [ ] **Step 5: Summarize the diff for the user and ask for approval** to commit (the spec, the plan and the code), push `feature/ats-scrapers`, and open a PR.

# ATS-API scrapers (Greenhouse, Lever, Ashby): design

**Status:** approved approach, 2026-12-06. Replaces the Hiring.cafe source (Phase B no-go, Cloudflare blocks automated access).

## Intent

Get tech jobs directly from the companies' applicant-tracking systems through their **official, public, no-auth job-board APIs**.
This is the same data aggregators like Hiring.cafe show, taken from the source and with permission. Scope is tech roles only for now;
the company list can grow later.

## Goals / non-goals

- **Goal:** three new sources (`greenhouse`, `lever`, `ashby`) feeding the existing Runner → upsert pipeline, tech roles only.
- **Non-goal:** discovering every company on an ATS; a config file or DB table for companies; location filtering.
- **Anti-goal:** ATS volume drowning out the other sources with non-tech roles (one company alone has ~800 jobs, mostly non-engineering).

## Approaches considered

| | Option | Verdict |
|---|---|---|
| Tech filter | **A. Title keywords** (`isTechRole(title)`, includes + excludes) | **Picked.** Same rule across all three ATSs, one table-driven test |
| | B. Department field | Rejected: department names vary per company and per ATS |
| | C. Store all, filter in UI | Rejected: thousands of non-tech rows |
| Company list | **Hard-coded slugs per ATS in Go** | **Picked.** Edit one line to add a company; enough at this size |
| | Config file / DB table | Later, if the list grows or users add companies |

## Design

Each scraper follows the `remotive.go` pattern: a `New…(client, baseURL, companies)` constructor plus a `Default…()` one, then `Name()` and `Scrape()`,
using `getJSON` and `setDescription`. Registered in `cmd/scraper/main.go`. **No change to the Runner, the schema or the services.**

| ATS | Endpoint (per company) | Mapping notes |
|---|---|---|
| Greenhouse | `boards-api.greenhouse.io/v1/boards/{slug}/jobs?content=true` | `content` is **entity-escaped HTML**: `html.UnescapeString` before `setDescription`. Company = `company_name`; URL = `absolute_url`; location = `location.name`; posted = `first_published` |
| Lever | `api.lever.co/v0/postings/{slug}?mode=json` | Description = `description` + each `lists[]` (`text` as heading + `content`) + `additional`. URL = `hostedUrl`; location = `categories.location`; type = `categories.commitment`; posted = `createdAt` (Unix ms); salary from `salaryRange` when present |
| Ashby | `api.ashbyhq.com/posting-api/job-board/{slug}?includeCompensation=true` | `descriptionHtml`; URL = `jobUrl`; salary = `compensation.compensationTierSummary`; type = `employmentType`; posted = `publishedAt` |

Lever and Ashby responses carry no company name, so the scraper stores a display name kept next to each slug (e.g. `{"openai", "OpenAI"}`).

**Shared:** `isTechRole(title string) bool` in `helpers.go`, a case-insensitive word match. It includes engineer, developer, software, SRE, devops, data,
machine learning/ML, AI, security, infrastructure, platform, frontend, backend, full-stack, mobile, iOS, Android, QA. It excludes sales,
solutions, account, recruiter, marketing, customer, support.

**Errors:** a company that fails (404, timeout, bad JSON) is logged and skipped; the other companies' jobs are still returned,
along with a joined error (`errors.Join`). The Runner already handles partial results.

**Starting company list (each slug verified 2026-12-06):**
- Greenhouse (18): stripe, airbnb, cloudflare, datadog, figma, discord, gitlab, reddit, dropbox, coinbase, robinhood, instacart, mongodb, elastic, twilio, databricks, anthropic, vercel
- Lever (6): spotify, palantir, zoox, matchgroup, outreach, ro
- Ashby (9): openai, notion, linear, ramp, supabase, posthog, replit, sentry, zapier

## Tests

- `isTechRole` table test, including traps: "Sales Engineer" → false, "Data Engineer" → true, "Customer Support Engineer" → false.
- One test per scraper against a **trimmed real response** saved in `testdata/` (per the Phase A rule: fixtures come from real API responses),
  served by `httptest`. It checks the mapping, the tech filter, the Greenhouse unescaping, and that one failing company doesn't lose the others' jobs.

## Left to the builder

The exact keyword lists (tune them on a live run), and how much each fixture is trimmed.

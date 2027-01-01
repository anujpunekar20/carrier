package jobs_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

func setup(t *testing.T) (*jobs.Service, *ent.Client) {
	t.Helper()
	client := testutil.NewClient(t)
	return jobs.NewService(client), client
}

func newUser(t *testing.T, client *ent.Client, email string) *ent.User {
	t.Helper()
	return client.User.Create().SetEmail(email).SaveX(t.Context())
}

func ptr[T any](v T) *T { return &v }

// create inserts a job through the service; url is derived from title+company.
func create(t *testing.T, svc *jobs.Service, in jobs.CreateJobInput) *ent.Job {
	t.Helper()
	if in.URL == "" {
		in.URL = fmt.Sprintf("https://example.com/%s/%s", in.Company, in.Title)
	}
	if in.Source == "" {
		in.Source = "test"
	}
	if in.ScrapedAt.IsZero() {
		in.ScrapedAt = time.Now()
	}
	j, err := svc.CreateJob(t.Context(), in)
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	return j
}

func titles(jobs []*ent.Job) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.Title
	}
	return out
}

// checkUpsert saves a batch, then a changed one that also holds a new job.
func checkUpsert(t *testing.T, svc *jobs.Service, client *ent.Client) {
	t.Helper()
	ctx := t.Context()
	first := time.Now().Add(-time.Hour).Truncate(time.Second)
	scraped := func(url, title string, salary *string, at time.Time) jobs.CreateJobInput {
		return jobs.CreateJobInput{
			Title:     title,
			Company:   "Acme",
			URL:       url,
			Source:    "test",
			ScrapedAt: at,
			Salary:    salary,
		}
	}

	created, err := svc.UpsertScrapedJobs(ctx, nil)
	attest.Ok(t, err)
	attest.Equal(t, created, 0)

	created, err = svc.UpsertScrapedJobs(ctx, []jobs.CreateJobInput{
		scraped("https://x.com/1", "Go Dev", ptr("$100k"), first),
		scraped("https://x.com/2", "Rust Dev", ptr("$200k"), first),
	})
	attest.Ok(t, err)
	attest.Equal(t, created, 2)
	tracked := client.Job.Query().Where(job.URL("https://x.com/1")).OnlyX(ctx)
	client.Application.
		Create().
		SetUserID(newUser(t, client, "a@x").ID).
		SetJobID(tracked.ID).
		SetNotes("called them").
		SaveX(ctx)

	second := first.Add(time.Hour)
	created, err = svc.UpsertScrapedJobs(ctx, []jobs.CreateJobInput{
		scraped("https://x.com/1", "Senior Go Dev", nil, second), // no salary any more
		scraped("https://x.com/2", "First copy", nil, second),
		scraped("https://x.com/3", "Java Dev", ptr("$300k"), second),
		scraped("https://x.com/2", "Last copy", ptr("$250k"), second),
	})
	attest.Ok(t, err)
	attest.Equal(t, created, 1)

	got := client.Job.Query().Order(job.ByURL()).AllX(ctx)
	attest.Equal(t, titles(got), []string{"Senior Go Dev", "Last copy", "Java Dev"})
	attest.Equal(t, []string{got[0].Salary, got[1].Salary, got[2].Salary}, []string{"", "$250k", "$300k"})
	attest.Equal(t, got[0].ID, tracked.ID)
	for _, j := range got {
		attest.True(t, j.ScrapedAt.Equal(second), attest.Sprintf("%s: %v", j.URL, j.ScrapedAt))
	}
	attest.Equal(t, client.Application.Query().OnlyX(ctx).Notes, "called them")

	// A column that no job in the batch has is emptied too.
	_, err = svc.UpsertScrapedJobs(ctx, []jobs.CreateJobInput{scraped("https://x.com/3", "Java Dev", nil, second)})
	attest.Ok(t, err)
	attest.Equal(t, client.Job.Query().Where(job.URL("https://x.com/3")).OnlyX(ctx).Salary, "")
}

func TestUpsertScrapedJobsPostgres(t *testing.T) {
	client := testutil.NewPostgres(t)
	checkUpsert(t, jobs.NewService(client), client)
}

func TestJobService(t *testing.T) {
	t.Run("CreateJob/OptionalFieldsUnsetWhenNil", func(t *testing.T) {
		svc, _ := setup(t)
		j := create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})

		attest.Equal(t, j.Location, "")
		attest.Equal(t, j.Description, "")
		attest.Zero(t, j.PostedOn)
	})

	t.Run("CreateJob/OptionalFieldsSet", func(t *testing.T) {
		svc, _ := setup(t)
		posted := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		j := create(t, svc, jobs.CreateJobInput{
			Title: "Go Dev", Company: "Acme",
			Location: ptr("Remote"), Salary: ptr("$100k"), EmploymentType: ptr("full-time"),
			Description: ptr("desc"), PostedOn: &posted,
		})

		attest.Equal(t, j.Location, "Remote")
		attest.Equal(t, j.Salary, "$100k")
		attest.Equal(t, j.EmploymentType, "full-time")
		attest.Equal(t, j.Description, "desc")
		attest.True(t, j.PostedOn.Equal(posted))
	})

	t.Run("CreateJob/DuplicateURLIsConstraintError", func(t *testing.T) {
		svc, _ := setup(t)
		in := jobs.CreateJobInput{Title: "A", Company: "Acme", URL: "https://x.com/1"}
		create(t, svc, in)

		in.ScrapedAt = time.Now()
		in.Source = "test"
		_, err := svc.CreateJob(t.Context(), in)
		var ce *ent.ConstraintError
		attest.True(t, errors.As(err, &ce))
	})

	t.Run("UpsertScrapedJobs/CreatedThenUpdated", func(t *testing.T) {
		svc, client := setup(t)
		checkUpsert(t, svc, client)
	})

	t.Run("GetJob/NotFound", func(t *testing.T) {
		svc, _ := setup(t)
		_, err := svc.GetJob(t.Context(), 0, 999)
		attest.True(t, ent.IsNotFound(err))
	})

	t.Run("ListJobs/PaginationDefaultsAndClamping", func(t *testing.T) {
		svc, _ := setup(t)
		for i := range 55 {
			create(t, svc, jobs.CreateJobInput{Title: fmt.Sprintf("job-%02d", i), Company: "Acme"})
		}

		cases := []struct {
			name              string
			page, limit       int
			wantPage, wantLen int
			wantLimit         int
		}{
			{"zero values default", 0, 0, 1, 20, 20},
			{"limit over 50 resets", 1, 51, 1, 20, 20},
			{"negative limit resets", 1, -1, 1, 20, 20},
			{"limit 50 allowed", 1, 50, 1, 50, 50},
			{"last page", 3, 20, 3, 15, 20},
			{"past the end", 5, 20, 5, 0, 20},
		}
		for _, c := range cases {
			res, err := svc.ListJobs(t.Context(), 0, jobs.ListJobsParams{Page: c.page, Limit: c.limit})
			attest.Ok(t, err)
			attest.Equal(t, res.Total, 55, attest.Sprint(c.name))
			attest.Equal(t, res.Page, c.wantPage, attest.Sprint(c.name))
			attest.Equal(t, res.Limit, c.wantLimit, attest.Sprint(c.name))
			attest.Equal(t, len(res.Jobs), c.wantLen, attest.Sprint(c.name))
		}
	})

	t.Run("ListJobs/Filters", func(t *testing.T) {
		svc, _ := setup(t)
		create(t, svc, jobs.CreateJobInput{Title: "Go Engineer", Company: "Acme Corp", Location: ptr("Berlin"),
			EmploymentType: ptr("Full-Time"), Source: "remotive"})
		create(t, svc, jobs.CreateJobInput{Title: "Designer", Company: "Globex", Location: ptr("Remote"),
			Description: ptr("Some GOLANG tooling"), EmploymentType: ptr("contract"), Source: "jobicy"})
		create(t, svc, jobs.CreateJobInput{Title: "Rust Engineer", Company: "Acme Labs", Location: ptr("Remote, EU"),
			EmploymentType: ptr("full-time-ish"), Source: "remotive"})

		cases := []struct {
			name string
			p    jobs.ListJobsParams
			want []string
		}{
			{"q matches title or description, case-insensitive", jobs.ListJobsParams{Query: "go"}, []string{"Designer", "Go Engineer"}},
			{"company is substring", jobs.ListJobsParams{Company: "acme"}, []string{"Rust Engineer", "Go Engineer"}},
			{"location is substring", jobs.ListJobsParams{Location: "remote"}, []string{"Rust Engineer", "Designer"}},
			{"employment_type is exact (not substring)", jobs.ListJobsParams{EmploymentType: "full-time"}, []string{"Go Engineer"}},
			{"source is exact, case-insensitive", jobs.ListJobsParams{Source: "REMOTIVE"}, []string{"Rust Engineer", "Go Engineer"}},
			{"filters combine with AND", jobs.ListJobsParams{Company: "acme", Location: "remote"}, []string{"Rust Engineer"}},
			{"no match", jobs.ListJobsParams{Query: "python"}, []string{}},
		}
		for _, c := range cases {
			res, err := svc.ListJobs(t.Context(), 0, c.p)
			attest.Ok(t, err)
			attest.Equal(t, titles(res.Jobs), c.want, attest.Sprint(c.name))
			attest.Equal(t, res.Total, len(c.want), attest.Sprint(c.name))
		}
	})

	t.Run("ListJobs/RegionAndSeniority", func(t *testing.T) {
		svc, _ := setup(t)
		create(t, svc, jobs.CreateJobInput{Title: "Backend Engineer", Company: "A", Region: "india"})
		create(t, svc, jobs.CreateJobInput{Title: "Senior Engineer", Company: "B", Region: "remote", Senior: true})
		create(t, svc, jobs.CreateJobInput{Title: "SF Engineer", Company: "C"})

		cases := []struct {
			name string
			p    jobs.ListJobsParams
			want []string
		}{
			{"india", jobs.ListJobsParams{Region: "india"}, []string{"Backend Engineer"}},
			{"remote", jobs.ListJobsParams{Region: "remote"}, []string{"Senior Engineer"}},
			{"india_remote", jobs.ListJobsParams{Region: "india_remote"}, []string{"Senior Engineer", "Backend Engineer"}},
			{"unknown region ignored", jobs.ListJobsParams{Region: "mars"}, []string{"SF Engineer", "Senior Engineer", "Backend Engineer"}},
			{"hide senior", jobs.ListJobsParams{HideSenior: true}, []string{"SF Engineer", "Backend Engineer"}},
			{"combined", jobs.ListJobsParams{Region: "india_remote", HideSenior: true}, []string{"Backend Engineer"}},
		}
		for _, c := range cases {
			res, err := svc.ListJobs(t.Context(), 0, c.p)
			attest.Ok(t, err)
			attest.Equal(t, titles(res.Jobs), c.want, attest.Sprint(c.name))
		}
	})

	t.Run("UpsertApplication/CreatesWithDefaultSaved", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		app, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, jobs.ApplicationInput{})
		attest.Ok(t, err)
		attest.Equal(t, app.Status, application.StatusSaved)
		attest.Equal(t, app.UserID, u.ID)
		attest.Equal(t, app.JobID, j.ID)
	})

	t.Run("UpsertApplication/PartialUpdateKeepsOtherField", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		up := func(in jobs.ApplicationInput) *ent.Application {
			t.Helper()
			app, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, in)
			attest.Ok(t, err)
			return app
		}
		applied := application.StatusApplied

		up(jobs.ApplicationInput{Notes: ptr("n1")})
		app := up(jobs.ApplicationInput{Status: &applied})
		attest.Equal(t, app.Status, applied)
		attest.Equal(t, app.Notes, "n1")
		app = up(jobs.ApplicationInput{Notes: ptr("n2")})
		attest.Equal(t, app.Status, applied)
		attest.Equal(t, app.Notes, "n2")
		app = up(jobs.ApplicationInput{})
		attest.Equal(t, app.Status, applied)
		attest.Equal(t, app.Notes, "n2")
		attest.Equal(t, client.Application.Query().CountX(t.Context()), 1)
	})

	t.Run("UpsertApplication/NotesLimit", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j1 := create(t, svc, jobs.CreateJobInput{Title: "A", Company: "Acme"})
		j2 := create(t, svc, jobs.CreateJobInput{Title: "B", Company: "Acme"})

		_, err := svc.UpsertApplication(t.Context(), u.ID, j1.ID, jobs.ApplicationInput{Notes: ptr(strings.Repeat("é", 5000))})
		attest.Ok(t, err)
		_, err = svc.UpsertApplication(t.Context(), u.ID, j2.ID, jobs.ApplicationInput{Notes: ptr(strings.Repeat("a", 5001))})
		attest.True(t, ent.IsValidationError(err))

		// existing row: conflict path must validate too
		_, err = svc.UpsertApplication(t.Context(), u.ID, j2.ID, jobs.ApplicationInput{})
		attest.Ok(t, err)
		_, err = svc.UpsertApplication(t.Context(), u.ID, j2.ID, jobs.ApplicationInput{Notes: ptr(strings.Repeat("a", 5001))})
		attest.True(t, ent.IsValidationError(err))
	})

	t.Run("UpsertApplication/UnknownJob", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		_, err := svc.UpsertApplication(t.Context(), u.ID, 9999, jobs.ApplicationInput{})
		attest.True(t, ent.IsNotFound(err))
	})

	t.Run("DeleteApplication", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		_, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, jobs.ApplicationInput{})
		attest.Ok(t, err)

		attest.Ok(t, svc.DeleteApplication(t.Context(), u.ID, j.ID))
		attest.True(t, ent.IsNotFound(svc.DeleteApplication(t.Context(), u.ID, j.ID)))
	})

	t.Run("ListJobs/OnlyOwnApplication", func(t *testing.T) {
		svc, client := setup(t)
		a, b := newUser(t, client, "a@x"), newUser(t, client, "b@x")
		j1 := create(t, svc, jobs.CreateJobInput{Title: "A", Company: "Acme"})
		create(t, svc, jobs.CreateJobInput{Title: "B", Company: "Acme"})
		applied := application.StatusApplied
		_, err := svc.UpsertApplication(t.Context(), a.ID, j1.ID, jobs.ApplicationInput{Status: &applied})
		attest.Ok(t, err)

		res, err := svc.ListJobs(t.Context(), a.ID, jobs.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, len(res.Jobs[0].Edges.Applications), 0)
		attest.Equal(t, len(res.Jobs[1].Edges.Applications), 1)

		res, err = svc.ListJobs(t.Context(), b.ID, jobs.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, len(res.Jobs[0].Edges.Applications), 0)
		attest.Equal(t, len(res.Jobs[1].Edges.Applications), 0)

		res, err = svc.ListJobs(t.Context(), b.ID, jobs.ListJobsParams{Status: "any"})
		attest.Ok(t, err)
		attest.Equal(t, res.Total, 0)

		got, err := svc.GetJob(t.Context(), b.ID, j1.ID)
		attest.Ok(t, err)
		attest.Equal(t, len(got.Edges.Applications), 0)
	})

	t.Run("ListJobs/StatusFilter", func(t *testing.T) {
		svc, client := setup(t)
		a := newUser(t, client, "a@x")
		j1 := create(t, svc, jobs.CreateJobInput{Title: "A", Company: "Acme"})
		j2 := create(t, svc, jobs.CreateJobInput{Title: "B", Company: "Acme"})
		create(t, svc, jobs.CreateJobInput{Title: "C", Company: "Acme"})
		saved, applied := application.StatusSaved, application.StatusApplied
		_, err := svc.UpsertApplication(t.Context(), a.ID, j1.ID, jobs.ApplicationInput{Status: &saved})
		attest.Ok(t, err)
		_, err = svc.UpsertApplication(t.Context(), a.ID, j2.ID, jobs.ApplicationInput{Status: &applied})
		attest.Ok(t, err)

		for status, want := range map[string][]string{
			"any": {"B", "A"}, "saved": {"A"}, "applied": {"B"}, "": {"C", "B", "A"}, "bogus": {"C", "B", "A"},
		} {
			res, err := svc.ListJobs(t.Context(), a.ID, jobs.ListJobsParams{Status: status})
			attest.Ok(t, err)
			attest.Equal(t, titles(res.Jobs), want, attest.Sprint(status))
		}
	})

	t.Run("JobDelete/CascadesApplications", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		_, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, jobs.ApplicationInput{})
		attest.Ok(t, err)

		attest.Ok(t, client.Job.DeleteOneID(j.ID).Exec(t.Context()))
		attest.Equal(t, client.Application.Query().CountX(t.Context()), 0)
	})
}

// databases runs search and order cases on both: they sort missing dates and
// escape LIKE patterns differently.
var databases = []struct {
	name string
	open func(*testing.T) *ent.Client
}{
	{"sqlite", testutil.NewClient},
	{"postgres", testutil.NewPostgres},
}

func day(d int) *time.Time {
	return ptr(time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC))
}

// seedDated creates jobs whose ID order differs from their date order.
func seedDated(t *testing.T, svc *jobs.Service) []*ent.Job {
	t.Helper()
	seed := []struct {
		title  string
		posted *time.Time
	}{
		{"undated old", nil},
		{"middle", day(2)},
		{"newest", day(3)},
		{"oldest", day(1)},
		{"middle tie", day(2)},
		{"undated new", nil},
	}
	out := make([]*ent.Job, len(seed))
	for i, s := range seed {
		out[i] = create(t, svc, jobs.CreateJobInput{Title: s.title, Company: "Acme", PostedOn: s.posted})
	}
	return out
}

var newestFirst = []string{"newest", "middle tie", "middle", "oldest", "undated new", "undated old"}

func TestNewestOrder(t *testing.T) {
	for _, d := range databases {
		for _, sort := range []string{"", "bogus", "fit"} {
			t.Run(d.name+"/sort="+sort, func(t *testing.T) {
				client := d.open(t)
				svc := jobs.NewService(client)
				uid := newUser(t, client, "a@x.com").ID // no resume
				seedDated(t, svc)

				for _, limit := range []int{1, 4, 50} {
					var got []string
					for page := 1; len(got) < len(newestFirst); page++ {
						res, err := svc.ListJobs(t.Context(), uid, jobs.ListJobsParams{Sort: sort, Page: page, Limit: limit})
						attest.Ok(t, err)
						attest.Equal(t, res.Sort, "")
						attest.NotEqual(t, len(res.Jobs), 0)
						got = append(got, titles(res.Jobs)...)
					}
					attest.Equal(t, got, newestFirst, attest.Sprint(limit))
				}
			})
		}
	}
}

func TestHugePage(t *testing.T) {
	for _, d := range databases {
		t.Run(d.name, func(t *testing.T) {
			svc := jobs.NewService(d.open(t))
			create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})

			for _, page := range []int{math.MaxInt, math.MaxInt/20 + 2, math.MaxInt64/2 + 2} {
				res, err := svc.ListJobs(t.Context(), 0, jobs.ListJobsParams{Page: page})
				attest.Ok(t, err)
				attest.Equal(t, res.Total, 1)
				attest.Equal(t, res.Page, page)
				attest.True(t, res.Jobs != nil) // JSON [], not null
				attest.Equal(t, len(res.Jobs), 0)
			}
		})
	}
}

// The list is most of what the database sends, and descriptions were most of the list.
func TestListWithoutDescriptions(t *testing.T) {
	for _, d := range databases {
		for _, sort := range []string{"", "fit"} {
			if d.name == "sqlite" && sort == "fit" {
				continue // no vectors
			}
			t.Run(d.name+"/sort="+sort, func(t *testing.T) {
				client := d.open(t)
				svc := jobs.NewService(client)
				uid := newUser(t, client, "a@x.com").ID
				if sort == "fit" {
					uid = userWithResume(t, client, "b@x.com", vector(1))
				}
				want := create(t, svc, jobs.CreateJobInput{
					Title:           "Go Dev",
					Company:         "Acme",
					Location:        ptr("Pune"),
					Salary:          ptr("10"),
					EmploymentType:  ptr("contract"),
					Description:     ptr("needs kafka"),
					DescriptionHTML: ptr("<p>needs kafka</p>"),
					PostedOn:        day(1),
					Region:          "india",
					Senior:          true,
				})
				client.Application.Create().SetUserID(uid).SetJobID(want.ID).ExecX(t.Context())

				res, err := svc.ListJobs(t.Context(), uid, jobs.ListJobsParams{Query: "kafka", Sort: sort})
				attest.Ok(t, err)
				attest.Equal(t, res.Sort, sort)
				attest.Equal(t, res.Total, 1)
				attest.Equal(t, len(res.Jobs), 1)
				attest.Equal(t, len(res.Jobs[0].Edges.Applications), 1)

				fields := func(v any) map[string]any {
					raw, err := json.Marshal(v)
					attest.Ok(t, err)
					var m map[string]any
					attest.Ok(t, json.Unmarshal(raw, &m))
					return m
				}
				listed := fields(res.Jobs[0])
				full, err := svc.GetJob(t.Context(), uid, want.ID)
				attest.Ok(t, err)
				detail := fields(full)
				attest.Equal(t, detail["description"], any("needs kafka"))
				attest.Equal(t, detail["description_html"], any("<p>needs kafka</p>"))
				delete(detail, "description")
				delete(detail, "description_html")
				attest.Equal(t, listed, detail) // all the rest is still there
			})
		}
	}
}

func TestSearch(t *testing.T) {
	tenWords := "a b c d e f g h i j"
	cases := []struct {
		name, q string
		want    []string // newest first
	}{
		{"words apart", "react typescript", []string{"Frontend"}},
		{"any order and case", "TypeScript REACT", []string{"Frontend"}},
		{"across title, company and description", "globex backend kafka", []string{"Backend"}},
		{"company name", "initech", []string{"Percent"}},
		{"one word missing", "react kafka", []string{}},
		{"repeated word", "react react", []string{"React only", "Frontend"}},
		{"percent is literal", "100%", []string{"Percent"}},
		{"underscore is literal", "node_js", []string{"Percent"}},
		{"backslash is literal", `C:\temp`, []string{"Percent"}},
		{"lone backslash", `\`, []string{"Percent"}},
		{"quotes", `"quoted" o'brien`, []string{"Percent"}},
		{"unicode spaces", "\u00a0react\u3000\ttypescript\n", []string{"Frontend"}},
		{"blank", " \t\u00a0 ", []string{"Decoy", "Percent", "Backend", "React only", "Frontend"}},
		{"eleventh word ignored", "react " + strings.Repeat("react ", 9) + "zzz", []string{"React only", "Frontend"}},
		{"tenth word counts", strings.Repeat("react ", 9) + "zzz", []string{}},
		{"ten different words", tenWords + " zzz", []string{"Decoy"}},
		{"very long query", strings.Repeat("x", 3000), []string{}},
	}
	for _, d := range databases {
		for _, c := range cases {
			t.Run(d.name+"/"+c.name, func(t *testing.T) {
				svc := jobs.NewService(d.open(t))
				for _, j := range [][3]string{
					{"Frontend", "Acme", "We use React daily. Also some TypeScript."},
					{"React only", "Acme", "React and CSS."},
					{"Backend", "Globex", "Go and Kafka."},
					{"Percent", "Initech", `100% remote node_js, C:\temp, "quoted" O'Brien`},
					{"Decoy", "Acme", "1000 nodexjs C:temp " + tenWords},
				} {
					create(t, svc, jobs.CreateJobInput{Title: j[0], Company: j[1], Description: ptr(j[2])})
				}

				res, err := svc.ListJobs(t.Context(), 0, jobs.ListJobsParams{Query: c.q})
				attest.Ok(t, err)
				attest.Equal(t, titles(res.Jobs), c.want)
				attest.Equal(t, res.Total, len(c.want))
			})
		}
		t.Run(d.name+"/no description and past the end", func(t *testing.T) {
			svc := jobs.NewService(d.open(t))
			create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme"})

			res, err := svc.ListJobs(t.Context(), 0, jobs.ListJobsParams{Query: "acme go", Page: 2})
			attest.Ok(t, err)
			attest.Equal(t, res.Total, 1)
			attest.Equal(t, len(res.Jobs), 0)
		})
	}
}

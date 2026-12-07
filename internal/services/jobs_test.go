package services_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

func setup(t *testing.T) (*services.JobService, *ent.Client) {
	t.Helper()
	client := testutil.NewClient(t)
	return services.NewJobService(client), client
}

func newUser(t *testing.T, client *ent.Client, email string) *ent.User {
	t.Helper()
	return client.User.Create().SetEmail(email).SaveX(t.Context())
}

func ptr[T any](v T) *T { return &v }

// create inserts a job through the service; url is derived from title+company.
func create(t *testing.T, svc *services.JobService, in services.CreateJobInput) *ent.Job {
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

func TestJobService(t *testing.T) {
	t.Run("CreateJob/OptionalFieldsUnsetWhenNil", func(t *testing.T) {
		svc, _ := setup(t)
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})

		attest.Equal(t, j.Location, "")
		attest.Equal(t, j.Description, "")
		attest.Zero(t, j.PostedOn)
	})

	t.Run("CreateJob/OptionalFieldsSet", func(t *testing.T) {
		svc, _ := setup(t)
		posted := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		j := create(t, svc, services.CreateJobInput{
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
		in := services.CreateJobInput{Title: "A", Company: "Acme", URL: "https://x.com/1"}
		create(t, svc, in)

		in.ScrapedAt = time.Now()
		in.Source = "test"
		_, err := svc.CreateJob(t.Context(), in)
		var ce *ent.ConstraintError
		attest.True(t, errors.As(err, &ce))
	})

	t.Run("UpsertScrapedJob/CreatedThenUpdated", func(t *testing.T) {
		svc, _ := setup(t)
		in := services.CreateJobInput{
			Title: "Go Dev", Company: "Acme", URL: "https://x.com/1", Source: "test",
			ScrapedAt: time.Now(), Salary: ptr("$100k"),
		}
		created, err := svc.UpsertScrapedJob(t.Context(), in)
		attest.Ok(t, err)
		attest.True(t, created)

		in.Title, in.Salary = "Senior Go Dev", nil // source dropped the salary
		created, err = svc.UpsertScrapedJob(t.Context(), in)
		attest.Ok(t, err)
		attest.False(t, created)

		res, err := svc.ListJobs(t.Context(), 0, services.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, res.Total, 1)
		attest.Equal(t, res.Jobs[0].Title, "Senior Go Dev")
		attest.Equal(t, res.Jobs[0].Salary, "") // cleared, mirrors the source
	})

	t.Run("GetJob/NotFound", func(t *testing.T) {
		svc, _ := setup(t)
		_, err := svc.GetJob(t.Context(), 0, 999)
		attest.True(t, ent.IsNotFound(err))
	})

	t.Run("ListJobs/PaginationDefaultsAndClamping", func(t *testing.T) {
		svc, _ := setup(t)
		for i := range 25 {
			create(t, svc, services.CreateJobInput{Title: fmt.Sprintf("job-%02d", i), Company: "Acme"})
		}

		cases := []struct {
			name              string
			page, limit       int
			wantPage, wantLen int
			wantLimit         int
		}{
			{"zero values default", 0, 0, 1, 20, 20},
			{"limit over 100 resets", 1, 101, 1, 20, 20},
			{"negative limit resets", 1, -5, 1, 20, 20},
			{"limit 100 allowed", 1, 100, 1, 25, 100},
			{"second page", 2, 20, 2, 5, 20},
			{"past the end", 5, 20, 5, 0, 20},
		}
		for _, c := range cases {
			res, err := svc.ListJobs(t.Context(), 0, services.ListJobsParams{Page: c.page, Limit: c.limit})
			attest.Ok(t, err)
			attest.Equal(t, res.Total, 25, attest.Sprint(c.name))
			attest.Equal(t, res.Page, c.wantPage, attest.Sprint(c.name))
			attest.Equal(t, res.Limit, c.wantLimit, attest.Sprint(c.name))
			attest.Equal(t, len(res.Jobs), c.wantLen, attest.Sprint(c.name))
		}
	})

	t.Run("ListJobs/OrderedByID", func(t *testing.T) {
		svc, _ := setup(t)
		for _, title := range []string{"c", "a", "b"} {
			create(t, svc, services.CreateJobInput{Title: title, Company: "Acme"})
		}
		res, err := svc.ListJobs(t.Context(), 0, services.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, titles(res.Jobs), []string{"c", "a", "b"})
	})

	t.Run("ListJobs/Filters", func(t *testing.T) {
		svc, _ := setup(t)
		create(t, svc, services.CreateJobInput{Title: "Go Engineer", Company: "Acme Corp", Location: ptr("Berlin"),
			EmploymentType: ptr("Full-Time"), Source: "remotive"})
		create(t, svc, services.CreateJobInput{Title: "Designer", Company: "Globex", Location: ptr("Remote"),
			Description: ptr("Some GOLANG tooling"), EmploymentType: ptr("contract"), Source: "jobicy"})
		create(t, svc, services.CreateJobInput{Title: "Rust Engineer", Company: "Acme Labs", Location: ptr("Remote, EU"),
			EmploymentType: ptr("full-time-ish"), Source: "remotive"})

		cases := []struct {
			name string
			p    services.ListJobsParams
			want []string
		}{
			{"q matches title or description, case-insensitive", services.ListJobsParams{Query: "go"}, []string{"Go Engineer", "Designer"}},
			{"company is substring", services.ListJobsParams{Company: "acme"}, []string{"Go Engineer", "Rust Engineer"}},
			{"location is substring", services.ListJobsParams{Location: "remote"}, []string{"Designer", "Rust Engineer"}},
			{"employment_type is exact (not substring)", services.ListJobsParams{EmploymentType: "full-time"}, []string{"Go Engineer"}},
			{"source is exact, case-insensitive", services.ListJobsParams{Source: "REMOTIVE"}, []string{"Go Engineer", "Rust Engineer"}},
			{"filters combine with AND", services.ListJobsParams{Company: "acme", Location: "remote"}, []string{"Rust Engineer"}},
			{"no match", services.ListJobsParams{Query: "python"}, []string{}},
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
		create(t, svc, services.CreateJobInput{Title: "Backend Engineer", Company: "A", Region: "india"})
		create(t, svc, services.CreateJobInput{Title: "Senior Engineer", Company: "B", Region: "remote", Senior: true})
		create(t, svc, services.CreateJobInput{Title: "SF Engineer", Company: "C"})

		cases := []struct {
			name string
			p    services.ListJobsParams
			want []string
		}{
			{"india", services.ListJobsParams{Region: "india"}, []string{"Backend Engineer"}},
			{"remote", services.ListJobsParams{Region: "remote"}, []string{"Senior Engineer"}},
			{"india_remote", services.ListJobsParams{Region: "india_remote"}, []string{"Backend Engineer", "Senior Engineer"}},
			{"unknown region ignored", services.ListJobsParams{Region: "mars"}, []string{"Backend Engineer", "Senior Engineer", "SF Engineer"}},
			{"hide senior", services.ListJobsParams{HideSenior: true}, []string{"Backend Engineer", "SF Engineer"}},
			{"combined", services.ListJobsParams{Region: "india_remote", HideSenior: true}, []string{"Backend Engineer"}},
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
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		app, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, services.ApplicationInput{})
		attest.Ok(t, err)
		attest.Equal(t, app.Status, application.StatusSaved)
		attest.Equal(t, app.UserID, u.ID)
		attest.Equal(t, app.JobID, j.ID)
	})

	t.Run("UpsertApplication/PartialUpdateKeepsOtherField", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		up := func(in services.ApplicationInput) *ent.Application {
			t.Helper()
			app, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, in)
			attest.Ok(t, err)
			return app
		}
		applied := application.StatusApplied

		up(services.ApplicationInput{Notes: ptr("n1")})
		app := up(services.ApplicationInput{Status: &applied})
		attest.Equal(t, app.Status, applied)
		attest.Equal(t, app.Notes, "n1")
		app = up(services.ApplicationInput{Notes: ptr("n2")})
		attest.Equal(t, app.Status, applied)
		attest.Equal(t, app.Notes, "n2")
		app = up(services.ApplicationInput{})
		attest.Equal(t, app.Status, applied)
		attest.Equal(t, app.Notes, "n2")
		attest.Equal(t, client.Application.Query().CountX(t.Context()), 1)
	})

	t.Run("UpsertApplication/NotesLimit", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j1 := create(t, svc, services.CreateJobInput{Title: "A", Company: "Acme"})
		j2 := create(t, svc, services.CreateJobInput{Title: "B", Company: "Acme"})

		_, err := svc.UpsertApplication(t.Context(), u.ID, j1.ID, services.ApplicationInput{Notes: ptr(strings.Repeat("é", 5000))})
		attest.Ok(t, err)
		_, err = svc.UpsertApplication(t.Context(), u.ID, j2.ID, services.ApplicationInput{Notes: ptr(strings.Repeat("a", 5001))})
		attest.True(t, ent.IsValidationError(err))

		// existing row: conflict path must validate too
		_, err = svc.UpsertApplication(t.Context(), u.ID, j2.ID, services.ApplicationInput{})
		attest.Ok(t, err)
		_, err = svc.UpsertApplication(t.Context(), u.ID, j2.ID, services.ApplicationInput{Notes: ptr(strings.Repeat("a", 5001))})
		attest.True(t, ent.IsValidationError(err))
	})

	t.Run("UpsertApplication/UnknownJob", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		_, err := svc.UpsertApplication(t.Context(), u.ID, 9999, services.ApplicationInput{})
		attest.True(t, ent.IsNotFound(err))
	})

	t.Run("DeleteApplication", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		_, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, services.ApplicationInput{})
		attest.Ok(t, err)

		attest.Ok(t, svc.DeleteApplication(t.Context(), u.ID, j.ID))
		attest.True(t, ent.IsNotFound(svc.DeleteApplication(t.Context(), u.ID, j.ID)))
	})

	t.Run("ListJobs/OnlyOwnApplication", func(t *testing.T) {
		svc, client := setup(t)
		a, b := newUser(t, client, "a@x"), newUser(t, client, "b@x")
		j1 := create(t, svc, services.CreateJobInput{Title: "A", Company: "Acme"})
		create(t, svc, services.CreateJobInput{Title: "B", Company: "Acme"})
		applied := application.StatusApplied
		_, err := svc.UpsertApplication(t.Context(), a.ID, j1.ID, services.ApplicationInput{Status: &applied})
		attest.Ok(t, err)

		res, err := svc.ListJobs(t.Context(), a.ID, services.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, len(res.Jobs[0].Edges.Applications), 1)
		attest.Equal(t, len(res.Jobs[1].Edges.Applications), 0)

		res, err = svc.ListJobs(t.Context(), b.ID, services.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, len(res.Jobs[0].Edges.Applications), 0)
		attest.Equal(t, len(res.Jobs[1].Edges.Applications), 0)

		res, err = svc.ListJobs(t.Context(), b.ID, services.ListJobsParams{Status: "any"})
		attest.Ok(t, err)
		attest.Equal(t, res.Total, 0)

		got, err := svc.GetJob(t.Context(), b.ID, j1.ID)
		attest.Ok(t, err)
		attest.Equal(t, len(got.Edges.Applications), 0)
	})

	t.Run("ListJobs/StatusFilter", func(t *testing.T) {
		svc, client := setup(t)
		a := newUser(t, client, "a@x")
		j1 := create(t, svc, services.CreateJobInput{Title: "A", Company: "Acme"})
		j2 := create(t, svc, services.CreateJobInput{Title: "B", Company: "Acme"})
		create(t, svc, services.CreateJobInput{Title: "C", Company: "Acme"})
		saved, applied := application.StatusSaved, application.StatusApplied
		_, err := svc.UpsertApplication(t.Context(), a.ID, j1.ID, services.ApplicationInput{Status: &saved})
		attest.Ok(t, err)
		_, err = svc.UpsertApplication(t.Context(), a.ID, j2.ID, services.ApplicationInput{Status: &applied})
		attest.Ok(t, err)

		for status, want := range map[string][]string{
			"any": {"A", "B"}, "saved": {"A"}, "applied": {"B"}, "": {"A", "B", "C"}, "bogus": {"A", "B", "C"},
		} {
			res, err := svc.ListJobs(t.Context(), a.ID, services.ListJobsParams{Status: status})
			attest.Ok(t, err)
			attest.Equal(t, titles(res.Jobs), want, attest.Sprint(status))
		}
	})

	t.Run("DeleteJob/CascadesApplications", func(t *testing.T) {
		svc, client := setup(t)
		u := newUser(t, client, "a@x")
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		_, err := svc.UpsertApplication(t.Context(), u.ID, j.ID, services.ApplicationInput{})
		attest.Ok(t, err)

		attest.Ok(t, svc.DeleteJob(t.Context(), j.ID))
		attest.Equal(t, client.Application.Query().CountX(t.Context()), 0)
	})

	t.Run("DeleteJob", func(t *testing.T) {
		svc, _ := setup(t)
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})

		attest.Ok(t, svc.DeleteJob(t.Context(), j.ID))
		_, err := svc.GetJob(t.Context(), 0, j.ID)
		attest.True(t, ent.IsNotFound(err))
		attest.True(t, ent.IsNotFound(svc.DeleteJob(t.Context(), j.ID)))
	})
}

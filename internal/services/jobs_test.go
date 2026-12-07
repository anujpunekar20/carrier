package services_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

func setup(t *testing.T) *services.JobService {
	t.Helper()
	return services.NewJobService(testutil.NewClient(t))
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
		svc := setup(t)
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})

		attest.Equal(t, j.Location, "")
		attest.Equal(t, j.Description, "")
		attest.Zero(t, j.PostedOn)
		attest.Equal(t, j.Status, job.StatusSaved)
	})

	t.Run("CreateJob/OptionalFieldsSet", func(t *testing.T) {
		svc := setup(t)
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
		svc := setup(t)
		in := services.CreateJobInput{Title: "A", Company: "Acme", URL: "https://x.com/1"}
		create(t, svc, in)

		in.ScrapedAt = time.Now()
		in.Source = "test"
		_, err := svc.CreateJob(t.Context(), in)
		var ce *ent.ConstraintError
		attest.True(t, errors.As(err, &ce))
	})

	t.Run("UpsertScrapedJob/CreatedThenUpdated", func(t *testing.T) {
		svc := setup(t)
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

		res, err := svc.ListJobs(t.Context(), services.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, res.Total, 1)
		attest.Equal(t, res.Jobs[0].Title, "Senior Go Dev")
		attest.Equal(t, res.Jobs[0].Salary, "") // cleared, mirrors the source
	})

	t.Run("GetJob/NotFound", func(t *testing.T) {
		svc := setup(t)
		_, err := svc.GetJob(t.Context(), 999)
		attest.True(t, ent.IsNotFound(err))
	})

	t.Run("ListJobs/PaginationDefaultsAndClamping", func(t *testing.T) {
		svc := setup(t)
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
			res, err := svc.ListJobs(t.Context(), services.ListJobsParams{Page: c.page, Limit: c.limit})
			attest.Ok(t, err)
			attest.Equal(t, res.Total, 25, attest.Sprint(c.name))
			attest.Equal(t, res.Page, c.wantPage, attest.Sprint(c.name))
			attest.Equal(t, res.Limit, c.wantLimit, attest.Sprint(c.name))
			attest.Equal(t, len(res.Jobs), c.wantLen, attest.Sprint(c.name))
		}
	})

	t.Run("ListJobs/OrderedByID", func(t *testing.T) {
		svc := setup(t)
		for _, title := range []string{"c", "a", "b"} {
			create(t, svc, services.CreateJobInput{Title: title, Company: "Acme"})
		}
		res, err := svc.ListJobs(t.Context(), services.ListJobsParams{})
		attest.Ok(t, err)
		attest.Equal(t, titles(res.Jobs), []string{"c", "a", "b"})
	})

	t.Run("ListJobs/Filters", func(t *testing.T) {
		svc := setup(t)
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
			res, err := svc.ListJobs(t.Context(), c.p)
			attest.Ok(t, err)
			attest.Equal(t, titles(res.Jobs), c.want, attest.Sprint(c.name))
			attest.Equal(t, res.Total, len(c.want), attest.Sprint(c.name))
		}
	})

	t.Run("ListJobs/RegionAndSeniority", func(t *testing.T) {
		svc := setup(t)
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
			res, err := svc.ListJobs(t.Context(), c.p)
			attest.Ok(t, err)
			attest.Equal(t, titles(res.Jobs), c.want, attest.Sprint(c.name))
		}
	})

	t.Run("UpdateJob/PartialUpdates", func(t *testing.T) {
		svc := setup(t)
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})

		applied := job.StatusApplied
		got, err := svc.UpdateJob(t.Context(), j.ID, services.UpdateJobInput{Status: &applied})
		attest.Ok(t, err)
		attest.Equal(t, got.Status, job.StatusApplied)
		attest.Equal(t, got.Notes, "")

		got, err = svc.UpdateJob(t.Context(), j.ID, services.UpdateJobInput{Notes: ptr("called recruiter")})
		attest.Ok(t, err)
		attest.Equal(t, got.Status, job.StatusApplied) // untouched
		attest.Equal(t, got.Notes, "called recruiter")

		got, err = svc.UpdateJob(t.Context(), j.ID, services.UpdateJobInput{Notes: ptr("")})
		attest.Ok(t, err)
		attest.Equal(t, got.Notes, "") // explicit empty clears
	})

	t.Run("UpdateJob/InvalidStatus", func(t *testing.T) {
		svc := setup(t)
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})
		bad := job.Status("ghosted")
		_, err := svc.UpdateJob(t.Context(), j.ID, services.UpdateJobInput{Status: &bad})
		attest.Error(t, err)
	})

	t.Run("UpdateJob/NotFound", func(t *testing.T) {
		svc := setup(t)
		_, err := svc.UpdateJob(t.Context(), 999, services.UpdateJobInput{Notes: ptr("x")})
		attest.True(t, ent.IsNotFound(err))
	})

	t.Run("DeleteJob", func(t *testing.T) {
		svc := setup(t)
		j := create(t, svc, services.CreateJobInput{Title: "Go Dev", Company: "Acme"})

		attest.Ok(t, svc.DeleteJob(t.Context(), j.ID))
		_, err := svc.GetJob(t.Context(), j.ID)
		attest.True(t, ent.IsNotFound(err))
		attest.True(t, ent.IsNotFound(svc.DeleteJob(t.Context(), j.ID)))
	})
}

package jobs_test

import (
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/pgvector/pgvector-go"
	"go.akshayshah.org/attest"
)

// vector is a full-size embedding starting with the given weights.
func vector(weights ...float32) pgvector.Vector {
	v := make([]float32, voyage.Dimensions)
	copy(v, weights)
	return pgvector.NewVector(v)
}

func embed(t *testing.T, client *ent.Client, j *ent.Job, v pgvector.Vector) {
	t.Helper()
	client.JobEmbedding.Create().
		SetJobID(j.ID).
		SetContentHash("hash").
		SetEmbedding(v).
		SaveX(t.Context())
}

// userWithResume creates a user whose resume vector is v and returns the id.
func userWithResume(t *testing.T, client *ent.Client, email string, v pgvector.Vector) int {
	t.Helper()
	u := newUser(t, client, email)
	client.Resume.Create().
		SetUserID(u.ID).
		SetText("resume").
		SetEmbedding(v).
		SaveX(t.Context())
	return u.ID
}

type fitFixture struct {
	svc                           *jobs.Service
	client                        *ent.Client
	uid                           int
	far, near, unembedded, middle *ent.Job
}

// setupFit seeds jobs in an order that differs from their fit order.
func setupFit(t *testing.T) fitFixture {
	t.Helper()
	client := testutil.NewPostgres(t)
	f := fitFixture{
		svc:    jobs.NewService(client),
		client: client,
		uid:    userWithResume(t, client, "a@x.com", vector(1)),
	}
	f.near = create(t, f.svc, jobs.CreateJobInput{Title: "near", Company: "Acme"})
	f.far = create(t, f.svc, jobs.CreateJobInput{Title: "far", Company: "Acme"})
	f.unembedded = create(t, f.svc, jobs.CreateJobInput{Title: "unembedded", Company: "Acme"})
	f.middle = create(t, f.svc, jobs.CreateJobInput{Title: "middle", Company: "Acme"})
	embed(t, client, f.far, vector(0, 1))
	embed(t, client, f.near, vector(1, 0.1))
	embed(t, client, f.middle, vector(1, 1))
	return f
}

func (f fitFixture) list(t *testing.T, userID int, p jobs.ListJobsParams) *jobs.ListJobsResult {
	t.Helper()
	p.Sort = "fit"
	result, err := f.svc.ListJobs(t.Context(), userID, p)
	attest.Ok(t, err)
	attest.Equal(t, result.Sort, "fit")
	return result
}

// pages reads n pages of one job each.
func (f fitFixture) pages(t *testing.T, n int) []string {
	t.Helper()
	got := make([]string, 0, n)
	for page := range n {
		result := f.list(t, f.uid, jobs.ListJobsParams{Page: page + 1, Limit: 1})
		attest.Equal(t, result.Total, n)
		got = append(got, titles(result.Jobs)...)
	}
	return got
}

func TestFitRanking(t *testing.T) {
	t.Run("OrdersByDistance", func(t *testing.T) {
		f := setupFit(t)

		result := f.list(t, f.uid, jobs.ListJobsParams{})

		attest.Equal(t, titles(result.Jobs), []string{"near", "middle", "far", "unembedded"})
		attest.Equal(t, result.Total, 4)
	})

	t.Run("Paginates", func(t *testing.T) {
		f := setupFit(t)

		attest.Equal(t, f.pages(t, 4), []string{"near", "middle", "far", "unembedded"})
	})

	t.Run("TiesAndUnembeddedFollowNewestOrder", func(t *testing.T) {
		f := setupFit(t)
		job := func(title string, posted *time.Time) *ent.Job {
			return create(t, f.svc, jobs.CreateJobInput{Title: title, Company: "Acme", PostedOn: posted})
		}
		// Dates disagree with ID order, so ID alone can't give the right answer.
		newer := job("tie newer", day(2))
		older := job("tie older", day(1))
		undated := job("tie undated", nil)
		job("unembedded newer", day(2))
		job("unembedded older", day(1))
		for _, j := range []*ent.Job{undated, older, newer} {
			embed(t, f.client, j, vector(1, 0.5))
		}

		attest.Equal(t, f.pages(t, 9), []string{
			"near", "tie newer", "tie older", "tie undated", "middle", "far",
			"unembedded newer", "unembedded older", "unembedded",
		})
	})

	// Every filter keeps far and near, which fit ranks against the default order.
	filtered := func(t *testing.T, f fitFixture, p jobs.ListJobsParams) {
		t.Helper()
		result := f.list(t, f.uid, p)
		attest.Equal(t, titles(result.Jobs), []string{"near", "far"})
		attest.Equal(t, result.Total, 2)
	}

	t.Run("CombinesWithFilters/Query", func(t *testing.T) {
		f := setupFit(t)

		filtered(t, f, jobs.ListJobsParams{Query: "ar"})
	})

	t.Run("CombinesWithFilters/Region", func(t *testing.T) {
		f := setupFit(t)
		f.client.Job.UpdateOne(f.far).SetRegion("india").ExecX(t.Context())
		f.client.Job.UpdateOne(f.near).SetRegion("india").ExecX(t.Context())

		filtered(t, f, jobs.ListJobsParams{Region: "india"})
	})

	t.Run("CombinesWithFilters/HideSenior", func(t *testing.T) {
		f := setupFit(t)
		f.client.Job.UpdateOne(f.unembedded).SetSenior(true).ExecX(t.Context())
		f.client.Job.UpdateOne(f.middle).SetSenior(true).ExecX(t.Context())

		filtered(t, f, jobs.ListJobsParams{HideSenior: true})
	})

	t.Run("CombinesWithFilters/Status", func(t *testing.T) {
		f := setupFit(t)
		other := newUser(t, f.client, "b@x.com")
		f.client.Application.Create().SetUserID(f.uid).SetJobID(f.far.ID).ExecX(t.Context())
		f.client.Application.Create().SetUserID(f.uid).SetJobID(f.near.ID).ExecX(t.Context())
		f.client.Application.Create().SetUserID(other.ID).SetJobID(f.middle.ID).ExecX(t.Context())

		filtered(t, f, jobs.ListJobsParams{Status: "saved"})
	})

	t.Run("UsesOwnResume", func(t *testing.T) {
		f := setupFit(t)
		other := userWithResume(t, f.client, "b@x.com", vector(0, 1))

		attest.Equal(t, f.list(t, f.uid, jobs.ListJobsParams{}).Jobs[0].Title, "near")
		attest.Equal(t, f.list(t, other, jobs.ListJobsParams{}).Jobs[0].Title, "far")
	})
}

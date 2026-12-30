package jobs_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/anujpunekar20/carrier/internal/ent/jobembedding"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/pgvector/pgvector-go"
	"go.akshayshah.org/attest"
)

// fakeEmbed records every call; call number failAt (1-based) fails.
type fakeEmbed struct {
	kinds  []voyage.InputType
	calls  [][]string
	failAt int
}

func (f *fakeEmbed) embed(_ context.Context, kind voyage.InputType, texts []string) ([][]float32, error) {
	f.kinds = append(f.kinds, kind)
	f.calls = append(f.calls, slices.Clone(texts))
	if len(f.calls) == f.failAt {
		return nil, errors.New("boom")
	}
	vectors := make([][]float32, len(texts))
	for i := range vectors {
		vectors[i] = []float32{float32(i), 1}
	}
	return vectors, nil
}

func (f *fakeEmbed) sizes() []int {
	sizes := make([]int, len(f.calls))
	for i, c := range f.calls {
		sizes[i] = len(c)
	}
	return sizes
}

func createMany(t *testing.T, svc *jobs.Service, n int, description string) {
	t.Helper()
	for i := range n {
		create(t, svc, jobs.CreateJobInput{
			Title:       fmt.Sprintf("Dev %d", i),
			Company:     "Acme",
			Description: ptr(description),
		})
	}
}

func TestEmbedPending(t *testing.T) {
	t.Run("EmbedsNewJobs", func(t *testing.T) {
		svc, client := setup(t)
		create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme", Description: ptr("Write Go")})
		create(t, svc, jobs.CreateJobInput{Title: "Rust Dev", Company: "Beta", Description: ptr("Write Rust")})
		f := &fakeEmbed{}

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 2)
		attest.Equal(t, f.kinds, []voyage.InputType{voyage.Document})
		attest.Equal(t, f.calls, [][]string{{"Go Dev\nAcme\n\nWrite Go", "Rust Dev\nBeta\n\nWrite Rust"}})
		attest.Equal(t, client.JobEmbedding.Query().CountX(t.Context()), 2)
	})

	t.Run("SkipsUnchanged", func(t *testing.T) {
		svc, client := setup(t)
		createMany(t, svc, 2, "same")
		f := &fakeEmbed{}
		_, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		client.Job.Update().SetScrapedAt(time.Now().Add(time.Hour)).ExecX(t.Context())

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 0)
		attest.Equal(t, len(f.calls), 1)
	})

	t.Run("ReembedsChanged", func(t *testing.T) {
		svc, client := setup(t)
		createMany(t, svc, 1, "old")
		j := create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme", Description: ptr("old")})
		f := &fakeEmbed{}
		_, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		row := client.JobEmbedding.Query().Where(jobembedding.JobID(j.ID))
		before := row.Clone().OnlyX(t.Context())
		client.JobEmbedding.UpdateOne(before).SetEmbedding(pgvector.NewVector([]float32{9})).ExecX(t.Context())
		client.Job.UpdateOne(j).SetDescription("new").ExecX(t.Context())

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 1)
		attest.Equal(t, f.calls[1], []string{"Go Dev\nAcme\n\nnew"})
		after := row.OnlyX(t.Context()) // Only: still one row for the job
		attest.NotEqual(t, after.ContentHash, before.ContentHash)
		attest.Equal(t, after.Embedding.Slice(), []float32{0, 1})
	})

	t.Run("CutsLongInput", func(t *testing.T) {
		svc, _ := setup(t)
		createMany(t, svc, 1, strings.Repeat("é", 30_000))
		f := &fakeEmbed{}

		_, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, utf8.RuneCountInString(f.calls[0][0]), 24_000)
		attest.True(t, utf8.ValidString(f.calls[0][0]))
	})

	t.Run("SplitsBatches/ByCount", func(t *testing.T) {
		svc, _ := setup(t)
		createMany(t, svc, 101, "short")
		f := &fakeEmbed{}

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 101)
		attest.Equal(t, f.sizes(), []int{100, 1})
	})

	t.Run("StoresOwnVector", func(t *testing.T) {
		svc, client := setup(t)
		createMany(t, svc, 101, "short") // two batches
		var calls int

		// Each vector names the job its text came from: "Dev 7" gets {7}.
		_, err := svc.EmbedPending(t.Context(), func(
			_ context.Context,
			_ voyage.InputType,
			texts []string,
		) ([][]float32, error) {
			calls++
			vectors := make([][]float32, len(texts))
			for i, text := range texts {
				var n float32
				if _, err := fmt.Sscanf(text, "Dev %f\n", &n); err != nil {
					return nil, err
				}
				vectors[i] = []float32{n}
			}
			return vectors, nil
		})

		attest.Ok(t, err)
		attest.Equal(t, calls, 2)
		rows := client.JobEmbedding.Query().WithJob().AllX(t.Context())
		attest.Equal(t, len(rows), 101)
		for _, row := range rows {
			attest.Equal(t, fmt.Sprintf("Dev %v", row.Embedding.Slice()[0]), row.Edges.Job.Title)
		}
	})

	t.Run("SplitsBatches/ByRunes", func(t *testing.T) {
		svc, _ := setup(t)
		createMany(t, svc, 30, strings.Repeat("é", 24_000))
		f := &fakeEmbed{}

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 30)
		attest.Equal(t, f.sizes(), []int{12, 12, 6})
	})

	t.Run("ReadsEveryPage", func(t *testing.T) {
		svc, _ := setup(t)
		createMany(t, svc, 501, "short")
		f := &fakeEmbed{}

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 501)
	})

	t.Run("ResumesAfterFailure", func(t *testing.T) {
		svc, client := setup(t)
		createMany(t, svc, 101, "short")
		f := &fakeEmbed{failAt: 2}

		n, err := svc.EmbedPending(t.Context(), f.embed)
		attest.Error(t, err)
		attest.Equal(t, n, 100)
		attest.Equal(t, client.JobEmbedding.Query().CountX(t.Context()), 100)

		n, err = svc.EmbedPending(t.Context(), f.embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 1)
		attest.Equal(t, len(f.calls[2]), 1)
	})
}

// TestEmbedPendingPostgres covers the bulk ON CONFLICT upsert into a real
// vector(1024) column.
func TestEmbedPendingPostgres(t *testing.T) {
	t.Run("UpsertsInPlace", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		svc := jobs.NewService(client)
		create(t, svc, jobs.CreateJobInput{Title: "Go Dev", Company: "Acme", Description: ptr("old")})
		j := create(t, svc, jobs.CreateJobInput{Title: "Rust Dev", Company: "Beta", Description: ptr("old")})

		// Records calls like fakeEmbed, but returns full-size vectors of fill.
		f := &fakeEmbed{}
		fill := float32(1)
		embed := func(ctx context.Context, kind voyage.InputType, texts []string) ([][]float32, error) {
			vectors, err := f.embed(ctx, kind, texts)
			for i := range vectors {
				vectors[i] = slices.Repeat([]float32{fill}, voyage.Dimensions)
			}
			return vectors, err
		}

		n, err := svc.EmbedPending(t.Context(), embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 2)
		rows := client.JobEmbedding.Query().Order(jobembedding.ByJobID())
		before := rows.Clone().AllX(t.Context())

		client.Job.UpdateOne(j).SetDescription("new").ExecX(t.Context())
		fill = 2
		n, err = svc.EmbedPending(t.Context(), embed)
		attest.Ok(t, err)
		attest.Equal(t, n, 1)
		attest.Equal(t, f.calls[1], []string{"Rust Dev\nBeta\n\nnew"})

		after := rows.AllX(t.Context())
		attest.Equal(t, len(after), 2)
		attest.Equal(t, after[0].ID, before[0].ID)
		attest.Equal(t, after[0].ContentHash, before[0].ContentHash)
		attest.Equal(t, after[0].Embedding.Slice(), before[0].Embedding.Slice())
		attest.Equal(t, after[1].ID, before[1].ID)
		attest.NotEqual(t, after[1].ContentHash, before[1].ContentHash)
		attest.Equal(t, after[1].Embedding.Slice(), slices.Repeat([]float32{2}, voyage.Dimensions))
	})
}

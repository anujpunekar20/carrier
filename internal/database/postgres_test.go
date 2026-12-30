package database_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect/sql/schema"

	"github.com/anujpunekar20/carrier/internal/ent/migrate"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/pgvector/pgvector-go"
	"go.akshayshah.org/attest"
)

func TestPostgres(t *testing.T) {
	t.Run("MigrateTwiceKeepsVectors", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		ctx := t.Context()

		values := make([]float32, 1024)
		for i := range values {
			values[i] = float32(i) / 1024
		}
		job := client.Job.
			Create().
			SetTitle("Go Engineer").
			SetCompany("Acme").
			SetURL("https://example.com/1").
			SetSource("test").
			SetScrapedAt(time.Now()).
			SaveX(ctx)
		row := client.JobEmbedding.
			Create().
			SetJobID(job.ID).
			SetContentHash("hash").
			SetEmbedding(pgvector.NewVector(values)).
			SaveX(ctx)

		flags := []schema.MigrateOption{
			migrate.WithDropIndex(true),
			migrate.WithDropColumn(true),
		}
		attest.Ok(t, client.Schema.Create(ctx, flags...))

		got := client.JobEmbedding.GetX(ctx, row.ID)
		attest.Equal(t, got.Embedding.Slice(), values)

		var plan bytes.Buffer
		attest.Ok(t, client.Schema.WriteTo(ctx, &plan, flags...))
		attest.False(t, strings.Contains(plan.String(), "ALTER"), attest.Sprintf("plan: %s", plan.String()))
		attest.False(t, strings.Contains(plan.String(), "DROP"), attest.Sprintf("plan: %s", plan.String()))
	})
}

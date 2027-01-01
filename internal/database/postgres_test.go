package database_test

import (
	"bytes"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/lib/pq"
	"github.com/lib/pq/pqerror"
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

		attest.Ok(t, database.Migrate(ctx, client))
		attest.Ok(t, database.CheckSchema(ctx, client))

		got := client.JobEmbedding.GetX(ctx, row.ID)
		attest.Equal(t, got.Embedding.Slice(), values)

		var plan bytes.Buffer
		attest.Ok(t, client.Schema.WriteTo(ctx, &plan))
		attest.False(t, strings.Contains(plan.String(), "ALTER"), attest.Sprintf("plan: %s", plan.String()))
		attest.False(t, strings.Contains(plan.String(), "DROP"), attest.Sprintf("plan: %s", plan.String()))
	})

	t.Run("MigrateKeepsUnknownColumns", func(t *testing.T) {
		client, db := openRaw(t)
		ctx := t.Context()
		attest.Ok(t, database.Migrate(ctx, client))

		// As left by a newer version of the code. The index is on a known column,
		// so it wouldn't just disappear with the extra one.
		execSQL(t, db,
			"ALTER TABLE jobs ADD COLUMN extra text CONSTRAINT jobs_extra_fk REFERENCES jobs (url)",
			"ALTER TABLE jobs ADD CONSTRAINT jobs_extra_check CHECK (company <> '')",
			"CREATE INDEX jobs_extra_company ON jobs (company)",
			`INSERT INTO jobs (title, company, url, source, scraped_at, extra)
				VALUES ('Go Engineer', 'Acme', 'https://example.com/1', 'test', now(), 'https://example.com/1')`,
			// A column the code knows and the database lacks is still added.
			"ALTER TABLE jobs DROP COLUMN senior",
		)

		attest.Ok(t, database.Migrate(ctx, client))

		var extra string
		attest.Ok(t, db.QueryRowContext(ctx, "SELECT extra FROM jobs").Scan(&extra))
		attest.Equal(t, extra, "https://example.com/1")
		var constraints string
		attest.Ok(t, db.QueryRowContext(ctx,
			`SELECT coalesce(string_agg(conname, ',' ORDER BY conname), '') FROM pg_constraint
				WHERE conname IN ('jobs_extra_check', 'jobs_extra_fk')`,
		).Scan(&constraints))
		attest.Equal(t, constraints, "jobs_extra_check,jobs_extra_fk")
		var indexes int
		attest.Ok(t, db.QueryRowContext(ctx,
			"SELECT count(*) FROM pg_indexes WHERE indexname = 'jobs_extra_company'",
		).Scan(&indexes))
		attest.Equal(t, indexes, 1)
		attest.Ok(t, database.CheckSchema(ctx, client))
	})

	// Databases made before accounts could be deleted have this constraint without
	// the cascade.
	t.Run("MigrateAddsCascade", func(t *testing.T) {
		client, db := openRaw(t)
		ctx := t.Context()
		attest.Ok(t, database.Migrate(ctx, client))
		execSQL(t, db,
			"ALTER TABLE applications DROP CONSTRAINT applications_users_applications",
			`ALTER TABLE applications ADD CONSTRAINT applications_users_applications
				FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE NO ACTION`,
			`INSERT INTO jobs (id, title, company, url, source, scraped_at)
				OVERRIDING SYSTEM VALUE VALUES (1, 'Go Engineer', 'Acme', 'https://example.com/1', 'test', now())`,
			`INSERT INTO users (id, email, created_at)
				OVERRIDING SYSTEM VALUE VALUES (1, 'a@x.com', now()), (2, 'b@x.com', now())`,
			`INSERT INTO applications (user_id, job_id, status, created_at, updated_at)
				VALUES (1, 1, 'saved', now(), now()), (2, 1, 'saved', now(), now())`,
		)
		_, err := db.ExecContext(ctx, "DELETE FROM users WHERE id = 1")
		attest.Error(t, err) // the old constraint refuses

		attest.Ok(t, database.Migrate(ctx, client))

		execSQL(t, db, "DELETE FROM users WHERE id = 1")
		attest.Equal(t, client.Application.Query().OnlyX(ctx).UserID, 2)
		var plan bytes.Buffer
		attest.Ok(t, client.Schema.WriteTo(ctx, &plan))
		attest.False(t, strings.Contains(plan.String(), "ALTER"), attest.Sprintf("plan: %s", plan.String()))
	})

	// The limits must not reach a migration, which may take longer, nor stay off
	// after it.
	t.Run("TimeLimits", func(t *testing.T) {
		client, db := openRaw(t)
		ctx := t.Context()
		execSQL(t, db,
			"CREATE TABLE seen (statement text, lock text, tag text)",
			`CREATE FUNCTION note() RETURNS event_trigger LANGUAGE plpgsql AS $$ BEGIN
				INSERT INTO seen VALUES (current_setting('statement_timeout'), current_setting('lock_timeout'), tg_tag);
			END $$`,
			"CREATE EVENT TRIGGER note ON ddl_command_start EXECUTE FUNCTION note()",
		)
		attest.Ok(t, database.Migrate(ctx, client))
		var statement, lock string
		attest.Ok(t, db.QueryRowContext(ctx,
			"SELECT string_agg(DISTINCT statement, ','), string_agg(DISTINCT lock, ',') FROM seen WHERE tag = 'CREATE TABLE'",
		).Scan(&statement, &lock))
		attest.Equal(t, statement, "0")
		attest.Equal(t, lock, "30s")

		client.User.Create().SetEmail("a@x.com").ExecX(ctx)
		attest.True(t, client.User.Query().
			Where(func(s *entsql.Selector) {
				s.Where(entsql.ExprP(`current_setting('statement_timeout') = '30s'
					AND current_setting('idle_in_transaction_session_timeout') = '10s'
					AND current_setting('lock_timeout') = '0'`))
			}).
			ExistX(ctx))
	})

	t.Run("CheckSchemaEmptyDatabase", func(t *testing.T) {
		client, _ := openRaw(t)
		var pqErr *pq.Error
		err := database.CheckSchema(t.Context(), client)
		attest.True(t, errors.As(err, &pqErr), attest.Sprintf("error: %v", err))
		attest.Equal(t, pqErr.Code, "42P01") // missing table

		attest.Ok(t, database.Migrate(t.Context(), client))
		attest.Ok(t, database.CheckSchema(t.Context(), client)) // no rows isn't an error
	})

	t.Run("CheckSchema", func(t *testing.T) {
		// 42P01 is a missing table, 42703 a missing column.
		for name, tc := range map[string]struct {
			damage string
			want   pqerror.Code
		}{
			"MissingColumn":      {"ALTER TABLE jobs DROP COLUMN senior", "42703"},
			"MissingEmbeddings":  {"DROP TABLE job_embeddings", "42P01"},
			"MissingEmbedColumn": {"ALTER TABLE job_embeddings DROP COLUMN content_hash", "42703"},
		} {
			t.Run(name, func(t *testing.T) {
				client, db := openRaw(t)
				ctx := t.Context()
				attest.Ok(t, database.Migrate(ctx, client))
				attest.Ok(t, database.CheckSchema(ctx, client))
				execSQL(t, db, tc.damage)

				var pqErr *pq.Error
				err := database.CheckSchema(ctx, client)
				attest.True(t, errors.As(err, &pqErr), attest.Sprintf("error: %v", err))
				attest.Equal(t, pqErr.Code, tc.want)

				attest.Ok(t, database.Migrate(ctx, client))
				attest.Ok(t, database.CheckSchema(ctx, client))
			})
		}
	})
}

// openRaw opens an empty database both as an ent client and for plain SQL.
func openRaw(t *testing.T) (*ent.Client, *sql.DB) {
	t.Helper()

	dbURL := testutil.NewPostgresURL(t)
	client, err := database.Open(t.Context(), dbURL)
	attest.Ok(t, err)
	t.Cleanup(func() { _ = client.Close() })
	db, err := sql.Open("postgres", dbURL)
	attest.Ok(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return client, db
}

func execSQL(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		_, err := db.ExecContext(t.Context(), statement)
		attest.Ok(t, err)
	}
}

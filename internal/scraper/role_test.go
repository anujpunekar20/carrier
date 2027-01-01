package scraper_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/anujpunekar20/carrier/internal/ent/job"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/scraper"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/lib/pq"
	"go.akshayshah.org/attest"
)

// The whole scraper, signed in as the role of scripts/scraper-role.sql. Needs psql.
func TestScraperRole(t *testing.T) {
	ctx := t.Context()
	dropRoleAfterwards(t)
	ownerURL := testutil.NewPostgresURL(t)
	owner, err := database.Open(ctx, ownerURL)
	attest.Ok(t, err)
	t.Cleanup(func() { _ = owner.Close() })
	attest.Ok(t, database.Migrate(ctx, owner))

	ownerDB, err := sql.Open("postgres", ownerURL)
	attest.Ok(t, err)
	t.Cleanup(func() { _ = ownerDB.Close() })
	ownerExec := func(statement string) {
		t.Helper()
		_, err := ownerDB.ExecContext(ctx, statement)
		attest.Ok(t, err, attest.Sprintf("%s", statement))
	}

	attest.Ok(t, runRoleScript(t, ownerURL, "first"))
	for add, undo := range map[string]string{
		"ALTER ROLE carrier_scraper SUPERUSER":      "ALTER ROLE carrier_scraper NOSUPERUSER",
		"ALTER ROLE carrier_scraper CREATEROLE":     "ALTER ROLE carrier_scraper NOCREATEROLE",
		"ALTER ROLE carrier_scraper CREATEDB":       "ALTER ROLE carrier_scraper NOCREATEDB",
		"ALTER ROLE carrier_scraper REPLICATION":    "ALTER ROLE carrier_scraper NOREPLICATION",
		"ALTER ROLE carrier_scraper BYPASSRLS":      "ALTER ROLE carrier_scraper NOBYPASSRLS",
		"GRANT pg_read_all_data TO carrier_scraper": "REVOKE pg_read_all_data FROM carrier_scraper",
	} {
		ownerExec(add)
		err := runRoleScript(t, ownerURL, "refused")
		attest.True(t, err != nil && strings.Contains(err.Error(), "rights from elsewhere"), attest.Sprintf("%s: %v", add, err))
		ownerExec(undo)
	}
	password := `second '"$#& \`
	attest.Ok(t, runRoleScript(t, ownerURL, password)) // again, with a new password

	attest.Ok(t, database.Migrate(ctx, owner)) // the API's next start
	var policies int
	attest.Ok(t, ownerDB.QueryRowContext(ctx,
		`SELECT count(*) FROM pg_policy p JOIN pg_class c ON c.oid = p.polrelid
			WHERE c.relname = 'jobs' AND c.relrowsecurity`,
	).Scan(&policies))
	attest.Equal(t, policies, 2)

	roleURL, err := url.Parse(ownerURL)
	attest.Ok(t, err)
	roleURL.User = url.UserPassword("carrier_scraper", password)
	client, err := database.Open(ctx, roleURL.String())
	attest.Ok(t, err)
	t.Cleanup(func() { _ = client.Close() })
	attest.Ok(t, database.CheckSchema(ctx, client))

	svc := jobs.NewService(client)
	embed := func(_ context.Context, _ voyage.InputType, texts []string) ([][]float32, error) {
		vectors := make([][]float32, len(texts))
		for i := range vectors {
			vectors[i] = make([]float32, voyage.Dimensions)
		}
		return vectors, nil
	}
	source := &stubScraper{name: "src", jobs: []scraper.Job{
		makeJob("Engineer", "Acme", "https://example.com/kept"),
		makeJob("Engineer", "Acme", "https://example.com/saved"),
		makeJob("Engineer", "Acme", "https://example.com/gone"),
	}}
	attest.Ok(t, scraper.NewRunner(svc, source).RunAll(ctx))
	n, err := svc.EmbedPending(ctx, embed)
	attest.Ok(t, err)
	attest.Equal(t, n, 3)

	user := owner.User.Create().SetEmail("a@x").SaveX(ctx)
	saved := owner.Job.Query().Where(job.URL("https://example.com/saved")).OnlyX(ctx)
	owner.Application.
		Create().
		SetUserID(user.ID).
		SetJobID(saved.ID).
		SetNotes("private").
		SaveX(ctx)

	source.jobs = []scraper.Job{makeJob("Staff Engineer", "Acme", "https://example.com/kept")}
	attest.Ok(t, scraper.NewRunner(svc, source).RunAll(ctx))
	n, err = svc.EmbedPending(ctx, embed)
	attest.Ok(t, err)
	attest.Equal(t, n, 1) // the new title

	urls := owner.Job.Query().Order(job.ByURL()).Select(job.FieldURL).StringsX(ctx)
	attest.Equal(t, urls, []string{"https://example.com/kept", "https://example.com/saved"})
	attest.Equal(t, owner.JobEmbedding.Query().CountX(ctx), 2) // the pruned job's is gone
	attest.Equal(t, owner.Application.Query().CountX(ctx), 1)

	ownerExec("CREATE TABLE added_later (id int)")
	db, err := sql.Open("postgres", roleURL.String())
	attest.Ok(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range []string{
		"SELECT FROM users",
		"SELECT FROM resumes",
		"SELECT FROM sessions",
		"SELECT FROM daily_usages",
		"SELECT FROM added_later",
		"SELECT notes FROM applications",
		"SELECT user_id FROM applications",
		"INSERT INTO applications (job_id) VALUES (1)",
		"UPDATE applications SET job_id = 1",
		"DELETE FROM applications",
		"TRUNCATE jobs CASCADE",
		"CREATE TABLE mine (id int)",
		"DROP TABLE jobs",
		"ALTER TABLE jobs ADD COLUMN mine int",
	} {
		_, err := db.ExecContext(ctx, statement)
		var pqErr *pq.Error
		attest.True(t, errors.As(err, &pqErr) && pqErr.Code == "42501", attest.Sprintf("%s: %v", statement, err))
	}

	// Even asked to remove every job, the role leaves the saved one. The owner needn't.
	_, err = db.ExecContext(ctx, "DELETE FROM jobs")
	attest.Ok(t, err)
	attest.Equal(t, owner.Job.Query().OnlyIDX(ctx), saved.ID)
	attest.Equal(t, owner.Application.Query().CountX(ctx), 1)
	owner.Job.DeleteOne(saved).ExecX(ctx)
	attest.Equal(t, owner.Application.Query().CountX(ctx), 0)
	owner.User.DeleteOne(user).ExecX(ctx)
}

// runRoleScript returns an error with psql's output if the script fails.
func runRoleScript(t *testing.T, dbURL, password string) error {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "psql", "-X", dbURL, "-f", "../../scripts/scraper-role.sql")
	cmd.Env = append(os.Environ(), "SCRAPER_PASSWORD="+password)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("psql: %w: %s", err, out)
	}
	return nil
}

// dropRoleAfterwards must be called before the database is created: roles belong to
// the whole server, and one with rights in a database can't be dropped.
func dropRoleAfterwards(t *testing.T) {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		return // the test skips
	}
	ctx := context.WithoutCancel(t.Context())
	t.Cleanup(func() {
		db, err := sql.Open("postgres", adminURL)
		attest.Ok(t, err)
		defer func() { _ = db.Close() }()
		_, err = db.ExecContext(ctx, "DROP ROLE IF EXISTS carrier_scraper")
		attest.Ok(t, err)
	})
}

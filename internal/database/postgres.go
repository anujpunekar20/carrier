package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"time"

	"ariga.io/atlas/sql/migrate"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/lib/pq"
)

func NewDB(cfg config.Config) (*ent.Client, error) {
	return Open(context.Background(), DSN(cfg))
}

// DSN builds the Postgres connection URL from cfg.
func DSN(cfg config.Config) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.DBUser, cfg.DBPassword),
		Host:     net.JoinHostPort(cfg.DBHost, cfg.DBPort),
		Path:     "/" + cfg.DBName,
		RawQuery: url.Values{"sslmode": {cfg.DBSSLMode}}.Encode(),
	}
	return u.String()
}

// Limits for every connection, because requests have none of their own: a query
// goes on after its visitor has left.
const (
	// Far more than the slowest queries need, a search and storing 100 embeddings.
	// One that gets there is waiting for a lock.
	statementTimeout = "30s"
	// Transactions here only hold queries, never a call to Voyage. Shorter than
	// statementTimeout: whoever waits for a transaction that hangs still gets its turn.
	idleInTransactionTimeout = "10s"
)

// Open connects to Postgres, enables pgvector and wraps the connection in Ent.
func Open(ctx context.Context, dsn string) (*ent.Client, error) {
	// Parses the settings now, so a bad one isn't reported as a pgvector failure.
	cfg, err := pq.NewConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid database settings: %w", withoutDSN(err))
	}
	cfg = cfg.Clone() // so that Runtime isn't nil
	cfg.Runtime["statement_timeout"] = statementTimeout
	cfg.Runtime["idle_in_transaction_session_timeout"] = idleInTransactionTimeout
	connector, err := pq.NewConnectorConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("invalid database settings: %w", withoutDSN(err))
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(2 * time.Minute)
	if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable pgvector: %w", withoutDSN(err))
	}
	return ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db))), nil
}

// Migrate creates and alters tables to match the schema. It never drops a column,
// index, foreign key or check, so ones an outdated copy doesn't know survive;
// removing one is a manual SQL step. Changes to those it does know still apply.
// Only the API calls it.
//
// A change may take as long as it needs, but waits at most 30 seconds for a table
// that is in use; all changes are in one transaction, so none stays half done.
func Migrate(ctx context.Context, client *ent.Client) error {
	return client.Schema.Create(
		ctx,
		// The option replaces Ent's defaults, so every kind is listed.
		schema.WithSkipChanges(
			schema.DropColumn|schema.DropIndex|schema.DropForeignKey|schema.DropCheck,
		),
		schema.WithApplyHook(func(next schema.Applier) schema.Applier {
			return schema.ApplyFunc(func(ctx context.Context, tx dialect.ExecQuerier, plan *migrate.Plan) error {
				if err := tx.Exec(ctx, "SET LOCAL statement_timeout = 0; SET LOCAL lock_timeout = '30s'", []any{}, nil); err != nil {
					return err
				}
				return next.Apply(ctx, tx, plan)
			})
		}),
	)
}

// CheckSchema reads one full row of the tables the scraper writes, so a missing
// table or column fails. Empty tables pass.
func CheckSchema(ctx context.Context, client *ent.Client) error {
	if _, err := client.Job.
		Query().
		Limit(1).
		All(ctx); err != nil {
		return err
	}
	_, err := client.JobEmbedding.
		Query().
		Limit(1).
		All(ctx)
	return err
}

// withoutDSN drops the *url.Error wrapper of a DSN parse failure, which quotes
// the whole connection URL, password included.
func withoutDSN(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

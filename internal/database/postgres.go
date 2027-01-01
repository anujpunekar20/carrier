package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/ent"
	_ "github.com/lib/pq" // register postgres driver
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

// Open connects to Postgres, enables pgvector and wraps the connection in Ent.
func Open(ctx context.Context, dsn string) (*ent.Client, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("error initializing db: %w", withoutDSN(err))
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(2 * time.Minute)
	if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable pgvector: %w", withoutDSN(err))
	}
	return ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db))), nil
}

// withoutDSN drops the *url.Error wrapper of a DSN parse failure, which quotes
// the whole connection URL, password included.
func withoutDSN(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

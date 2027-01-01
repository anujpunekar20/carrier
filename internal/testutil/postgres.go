package testutil

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/database"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/lib/pq"
)

// NewPostgresURL creates an empty database of its own on the server at
// TEST_DATABASE_URL and returns its URL. The database is dropped on cleanup.
//
// Without TEST_DATABASE_URL the test is skipped, or fails when CI is set.
func NewPostgresURL(t *testing.T) string {
	t.Helper()

	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL not set; run make test-pg")
	}
	dbURL, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	admin, err := sql.Open("postgres", adminURL)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })

	name := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+pq.QuoteIdentifier(name)); err != nil {
		t.Fatalf("create database: %v", err)
	}
	// Cleanups run last-in first-out, after t.Context() is cancelled.
	ctx := context.WithoutCancel(t.Context())
	t.Cleanup(func() {
		if _, err := admin.ExecContext(ctx, "DROP DATABASE "+pq.QuoteIdentifier(name)+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})

	dbURL.Path = "/" + name
	return dbURL.String()
}

// NewPostgres is NewPostgresURL opened and migrated, as an ent client.
func NewPostgres(t *testing.T) *ent.Client {
	t.Helper()

	client, err := database.Open(t.Context(), NewPostgresURL(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	if err := database.Migrate(t.Context(), client); err != nil {
		t.Fatalf("migrate schema: %v", err)
	}
	return client
}

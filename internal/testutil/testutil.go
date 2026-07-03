package testutil

import (
	"database/sql"
	"fmt"
	"testing"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/ent"
	_ "modernc.org/sqlite" // register sqlite driver
)

// NewClient opens an isolated in-memory SQLite database, runs the ent schema
// migration, registers cleanup, and returns the ent client.
//
// Each call gets its own database keyed by t.Name(), so subtests never share
// state even when run in parallel.
func NewClient(t *testing.T) *ent.Client {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// Single connection required so PRAGMA foreign_keys sticks across queries.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(t.Context(), "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("enable foreign_keys: %v", err)
	}

	drv := entsql.OpenDB("sqlite3", db)
	client := ent.NewClient(ent.Driver(drv))

	if err := client.Schema.Create(t.Context()); err != nil {
		t.Fatalf("migrate schema: %v", err)
	}

	t.Cleanup(func() {
		_ = client.Close()
		_ = db.Close()
	})

	return client
}

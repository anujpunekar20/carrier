package testutil

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/gofiber/fiber/v3"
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

// Do sends an anonymous test request.
func Do(t *testing.T, app *fiber.App, method, path string, body any) *http.Response {
	t.Helper()
	return DoAs(t, app, "", method, path, body)
}

// DoAs sends a test request with the given Cookie header (may be empty).
func DoAs(t *testing.T, app *fiber.App, cookie, method, path string, body any) *http.Response {
	t.Helper()
	var b *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		b = bytes.NewReader(raw)
	} else {
		b = bytes.NewReader(nil)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, b)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	// Buffer the body so the caller can read it, then close the real body.
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp
}

// Listen serves app on a free port of 127.0.0.1 and returns its address. Unlike
// with Do, the app sees a real connection, as it would from a proxy.
func Listen(t *testing.T, app *fiber.App) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(time.Second) })
	return "http://" + ln.Addr().String()
}

// Decode decodes the response body into v.
func Decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

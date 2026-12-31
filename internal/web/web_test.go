package web_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/anujpunekar20/carrier/internal/web"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

const (
	page      = "<!doctype html>the page"
	immutable = "public, max-age=31536000, immutable"
)

// setup builds a website folder with a file beside it that must never be served.
func setup(t *testing.T) *fiber.App {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "site")
	for name, body := range map[string]string{
		"../secret.txt":         "SECRET",
		"200.html":              page,
		"robots.txt":            "User-agent: *",
		"_app/version.json":     "{}",
		"_app/immutable/a.js":   "export {}",
		"_app/immutable/w.mjs":  "export {}",
		"_app/immutable/.keep":  "",
		"_app/immutable/s/b.js": "export {}",
	} {
		path := filepath.Join(dir, name)
		attest.Ok(t, os.MkdirAll(filepath.Dir(path), 0o750))
		attest.Ok(t, os.WriteFile(path, []byte(body), 0o600))
	}
	app := fiber.New()
	web.Register(app, dir)
	return app
}

func get(
	t *testing.T,
	app *fiber.App,
	method string,
	path string,
	header ...string,
) (*http.Response, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	resp, err := app.Test(req)
	attest.Ok(t, err)
	body, err := io.ReadAll(resp.Body)
	attest.Ok(t, err)
	attest.Ok(t, resp.Body.Close())
	return resp, string(body)
}

func TestRegister(t *testing.T) {
	t.Run("Page", func(t *testing.T) {
		app := setup(t)
		for _, path := range []string{
			"/",
			"/jobs/1",
			"/resume",
			"/?q=go&page=2",
			"/jobs/1?from=list",
			"/favicon.ico",
			"/apis",
		} {
			resp, body := get(t, app, http.MethodGet, path)
			attest.Equal(t, resp.StatusCode, http.StatusOK, attest.Sprintf("%s", path))
			attest.Equal(t, body, page, attest.Sprintf("%s", path))
			attest.Equal(t, resp.Header.Get("Cache-Control"), "no-cache", attest.Sprintf("%s", path))
			attest.Equal(t, resp.Header.Get("Content-Type"), "text/html; charset=utf-8", attest.Sprintf("%s", path))
		}
	})
	t.Run("Head", func(t *testing.T) {
		app := setup(t)
		for path, cache := range map[string]string{
			"/jobs/1":              "no-cache",
			"/_app/immutable/a.js": immutable,
		} {
			resp, body := get(t, app, http.MethodHead, path)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
			attest.Equal(t, resp.Header.Get("Cache-Control"), cache)
			attest.Equal(t, body, "")
		}
	})
	t.Run("Assets", func(t *testing.T) {
		app := setup(t)
		for path, want := range map[string][2]string{
			"/_app/immutable/a.js":     {immutable, "text/javascript; charset=utf-8"},
			"/_app/immutable/w.mjs":    {immutable, "text/javascript; charset=utf-8"},
			"/_app/immutable/s/b.js?v": {immutable, "text/javascript; charset=utf-8"},
			"/_app/version.json":       {"no-cache", "application/json"},
			"/robots.txt":              {"no-cache", "text/plain; charset=utf-8"},
			"/200.html":                {"no-cache", "text/html; charset=utf-8"},
			// Decides caching by the file served, not by how the address is written.
			"/_app/immutable/..%2f..%2frobots.txt": {"no-cache", "text/plain; charset=utf-8"},
		} {
			resp, _ := get(t, app, http.MethodGet, path)
			attest.Equal(t, resp.StatusCode, http.StatusOK, attest.Sprintf("%s", path))
			attest.Equal(t, resp.Header.Get("Cache-Control"), want[0], attest.Sprintf("%s", path))
			attest.Equal(t, resp.Header.Get("Content-Type"), want[1], attest.Sprintf("%s", path))
		}
	})
	t.Run("Conditional", func(t *testing.T) {
		app := setup(t)
		resp, _ := get(t, app, http.MethodGet, "/_app/immutable/a.js")
		since := resp.Header.Get("Last-Modified")

		resp, _ = get(t, app, http.MethodGet, "/_app/immutable/a.js", "If-Modified-Since", since)
		attest.Equal(t, resp.StatusCode, http.StatusNotModified)
		attest.Equal(t, resp.Header.Get("Cache-Control"), immutable)

		// The page is always sent whole: an older image has older file times.
		resp, body := get(t, app, http.MethodGet, "/", "If-Modified-Since", since)
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		attest.Equal(t, body, page)

		resp, body = get(t, app, http.MethodGet, "/_app/immutable/a.js", "Range", "bytes=0-1")
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		attest.Equal(t, body, "export {}")
	})
	t.Run("MissingAsset", func(t *testing.T) {
		app := setup(t)
		for _, path := range []string{
			"/_app/immutable/gone.js",
			"/_app/",
			"/_app/immutable/",
			"/_app/immutable",
			"/_app%2fimmutable%2fgone.js",
			// Would name a file with no hash if decoded again.
			"/_app/immutable/%252e%252e/%252e%252e/200.html",
			"/_app/immutable/%252e%252e/version.json",
			"/_app/immutable/..%5c..%5crobots.txt",
		} {
			resp, body := get(t, app, http.MethodGet, path)
			attest.Equal(t, resp.StatusCode, http.StatusNotFound, attest.Sprintf("%s", path))
			attest.NotEqual(t, body, page, attest.Sprintf("%s", path))
			attest.Equal(t, resp.Header.Get("Cache-Control"), "no-store", attest.Sprintf("%s", path))
		}
	})
	t.Run("Traversal", func(t *testing.T) {
		app := setup(t)
		for _, path := range []string{
			"/../secret.txt",
			"/%2e%2e/secret.txt",
			"/..%2fsecret.txt",
			"/%252e%252e%252fsecret.txt",
			"/..%5csecret.txt",
			"/_app/../../secret.txt",
			"//../secret.txt",
			"/%00../secret.txt",
		} {
			_, body := get(t, app, http.MethodGet, path)
			attest.NotEqual(t, body, "SECRET", attest.Sprintf("%s", path))
		}
	})
	t.Run("OtherMethods", func(t *testing.T) {
		app := setup(t)
		for _, path := range []string{"/jobs/1", "/robots.txt"} {
			resp, body := get(t, app, http.MethodPost, path)
			attest.True(t, resp.StatusCode >= 400)
			attest.NotEqual(t, body, page)
		}
	})
	t.Run("EmptyDir", func(t *testing.T) {
		app := fiber.New()
		web.Register(app, "")
		resp, _ := get(t, app, http.MethodGet, "/")
		attest.Equal(t, resp.StatusCode, http.StatusNotFound)
	})
	// A broken build must stop the start, so the host keeps the previous one.
	t.Run("BrokenDir", func(t *testing.T) {
		for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), "gone")} {
			func() {
				defer func() {
					attest.True(t, recover() != nil, attest.Sprintf("%s", dir))
				}()
				web.Register(fiber.New(), dir)
			}()
		}
	})
}

package main

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

const page = "<!doctype html>the page"

func setup(t *testing.T, webDir string) (*fiber.App, *ent.Client) {
	t.Helper()
	client := testutil.NewClient(t)
	return newApp(config.Config{
		AppURL:             "http://app.test",
		GoogleClientID:     "id",
		GoogleClientSecret: "secret",
		WebDir:             webDir,
	}, client), client
}

func site(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	attest.Ok(t, os.WriteFile(filepath.Join(dir, "200.html"), []byte(page), 0o600))
	return dir
}

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	attest.Ok(t, err)
	return string(b)
}

func isJSON(resp *http.Response) bool {
	return strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json")
}

func TestNewApp(t *testing.T) {
	// The host restarts the app when this fails, so it must not need the database.
	t.Run("Healthz", func(t *testing.T) {
		app, client := setup(t, site(t))
		attest.Ok(t, client.Close())
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			resp := testutil.DoAs(t, app, "session=x", method, "/healthz", nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
			attest.NotEqual(t, body(t, resp), page)
			attest.Equal(t, resp.Header.Get("Cache-Control"), "")
		}
	})
	t.Run("WebsiteSkipsDatabase", func(t *testing.T) {
		app, client := setup(t, site(t))
		attest.Ok(t, client.Close())
		resp := testutil.DoAs(t, app, "session=x", http.MethodGet, "/jobs/1", nil)
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		attest.Equal(t, body(t, resp), page)
	})
	t.Run("UnknownAPIPath", func(t *testing.T) {
		app, _ := setup(t, site(t))
		for _, path := range []string{
			"/api",
			"/api/",
			"/api/nope",
			"/api/v1/nope",
			"/API/nope",
		} {
			for _, method := range []string{
				http.MethodGet,
				http.MethodPost,
				http.MethodPut,
				http.MethodPatch,
				http.MethodDelete,
			} {
				resp := testutil.Do(t, app, method, path, nil)
				attest.Equal(t, resp.StatusCode, http.StatusNotFound, attest.Sprintf("%s %s", method, path))
				attest.True(t, isJSON(resp), attest.Sprintf("%s %s", method, path))
			}
			resp := testutil.Do(t, app, http.MethodHead, path, nil)
			attest.Equal(t, resp.StatusCode, http.StatusNotFound, attest.Sprintf("HEAD %s", path))
		}
	})
	// Written so that no /api route matches; the website must not answer either.
	t.Run("DisguisedAPIPath", func(t *testing.T) {
		app, _ := setup(t, site(t))
		for _, path := range []string{"//api/v1/nope", "/api%2fnope", "/%61pi/v1/nope"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				resp := testutil.Do(t, app, method, path, nil)
				attest.Equal(t, resp.StatusCode, http.StatusNotFound, attest.Sprintf("%s %s", method, path))
				attest.True(t, isJSON(resp), attest.Sprintf("%s %s", method, path))
			}
		}
	})
	t.Run("APIStillAnswers", func(t *testing.T) {
		app, _ := setup(t, site(t))
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			resp := testutil.Do(t, app, method, "/api/v1/jobs/list", nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK, attest.Sprintf("%s", method))
			attest.True(t, isJSON(resp))
		}
		resp := testutil.Do(t, app, http.MethodGet, "/api/v1/auth/me", nil)
		attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
		resp = testutil.Do(t, app, http.MethodGet, "/api/v1/resume", nil)
		attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
		attest.Equal(t, resp.Header.Get("Cache-Control"), "no-store")
	})
	t.Run("CORS", func(t *testing.T) {
		app, _ := setup(t, site(t))
		for _, path := range []string{"/api/v1/jobs/list", "/api/v1/nope"} {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, path, http.NoBody)
			req.Header.Set("Origin", "http://app.test")
			req.Header.Set("Access-Control-Request-Method", http.MethodGet)
			resp, err := app.Test(req)
			attest.Ok(t, err)
			attest.Ok(t, resp.Body.Close())
			attest.Equal(t, resp.StatusCode, http.StatusNoContent)
			attest.Equal(t, resp.Header.Get("Access-Control-Allow-Origin"), "http://app.test")
			attest.Equal(t, resp.Header.Get("Access-Control-Allow-Credentials"), "true")
		}
	})
	t.Run("SessionOnAPI", func(t *testing.T) {
		app, client := setup(t, site(t))
		attest.Ok(t, client.Close())
		resp := testutil.DoAs(t, app, "session=x", http.MethodGet, "/api/v1/auth/me", nil)
		attest.Equal(t, resp.StatusCode, http.StatusInternalServerError)
		attest.True(t, isJSON(resp))
	})
	t.Run("PostToPage", func(t *testing.T) {
		app, _ := setup(t, site(t))
		resp := testutil.Do(t, app, http.MethodPost, "/jobs/1", nil)
		attest.True(t, resp.StatusCode >= 400)
		attest.True(t, isJSON(resp))
	})
	t.Run("NoWebDir", func(t *testing.T) {
		app, _ := setup(t, "")
		resp := testutil.Do(t, app, http.MethodGet, "/", nil)
		attest.Equal(t, resp.StatusCode, http.StatusNotFound)
		attest.True(t, isJSON(resp))
	})
	// Runs after `npm run build`: the real build, served by the real wiring.
	t.Run("RealBuild", func(t *testing.T) {
		dir := filepath.Join("..", "..", "web", "app", "build")
		if _, err := os.Stat(filepath.Join(dir, "200.html")); err != nil {
			t.Skip("website not built")
		}
		app, _ := setup(t, dir)
		resp := testutil.Do(t, app, http.MethodGet, "/jobs/1", nil)
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		html := body(t, resp)
		assets := regexp.MustCompile(`"(/_app/immutable/[^"]+)"`).FindAllStringSubmatch(html, -1)
		attest.True(t, len(assets) > 0, attest.Sprintf("no absolute asset links in %s", html))
		// The loading page would wait for any stylesheet but its own.
		attest.Equal(t, strings.Count(html, "stylesheet"), 1, attest.Sprintf("more than loading.css in %s", html))
		attest.True(t, strings.Contains(html, `.css" rel="preload" as="style">`), attest.Sprintf("no app styles in %s", html))
		// Without the hash of its inline script in the policy, the app wouldn't start.
		policy := regexp.MustCompile(`<meta http-equiv="content-security-policy" content="([^"]+)">`).FindStringSubmatch(html)
		attest.Equal(t, len(policy), 2, attest.Sprintf("no policy in %s", html))
		scripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllStringSubmatch(html, -1)
		attest.Equal(t, len(scripts), 1)
		sum := sha256.Sum256([]byte(scripts[0][1]))
		hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		attest.True(t, strings.Contains(policy[1], "script-src 'self' "+hash+";"), attest.Sprintf("no %s in %s", hash, policy[1]))
		// Jobs stored before images were dropped may still hold some.
		attest.True(t, strings.Contains(policy[1], "img-src 'self' data:;"), attest.Sprint(policy[1]))
		workers, err := filepath.Glob(filepath.Join(dir, "_app", "immutable", "*", "*.mjs"))
		attest.Ok(t, err)
		attest.True(t, len(workers) > 0, attest.Sprintf("no .mjs worker in the build"))
		for _, w := range workers {
			rel, err := filepath.Rel(dir, w)
			attest.Ok(t, err)
			assets = append(assets, []string{"", "/" + filepath.ToSlash(rel)})
		}
		for _, a := range assets {
			resp := testutil.Do(t, app, http.MethodGet, a[1], nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK, attest.Sprintf("%s", a[1]))
			attest.Equal(t, resp.Header.Get("Cache-Control"), "public, max-age=31536000, immutable")
			if strings.HasSuffix(a[1], "js") {
				attest.Equal(t, resp.Header.Get("Content-Type"), "text/javascript; charset=utf-8", attest.Sprintf("%s", a[1]))
			}
		}
	})
}

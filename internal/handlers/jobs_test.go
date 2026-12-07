package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/handlers"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/routes"
	"github.com/anujpunekar20/carrier/internal/services"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

// setup creates an isolated in-memory SQLite DB, wires the full stack, and
// returns the Fiber app and the ent client for seeding data.
func setup(t *testing.T) (*fiber.App, *ent.Client) {
	t.Helper()

	client := testutil.NewClient(t)
	u, err := services.NewUserService(client).EnsureUser(t.Context(), "test@carrier.local")
	if err != nil {
		t.Fatalf("ensure user: %v", err)
	}
	svc := services.NewJobService(client)
	handler := handlers.NewJobHandler(svc)

	app := fiber.New()
	app.Use(middleware.LocalUser(u.ID))
	routes.Register(app, handler)

	return app, client
}

// seed inserts a job and returns it.
func seed(t *testing.T, client *ent.Client, title, company, location, source string) *ent.Job {
	t.Helper()
	j, err := client.Job.Create().
		SetTitle(title).
		SetCompany(company).
		SetLocation(location).
		SetURL(fmt.Sprintf("https://example.com/%s/%s", company, title)).
		SetSource(source).
		SetScrapedAt(time.Now()).
		Save(t.Context())
	if err != nil {
		t.Fatalf("seed job: %v", err)
	}
	return j
}

// do sends a test request and returns the response.
func do(t *testing.T, app *fiber.App, method, path string, body any) *http.Response {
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

// decode decodes the response body into v.
func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func TestJobHandlers(t *testing.T) {
	t.Run("ListJobs", func(t *testing.T) {
		t.Run("empty", func(t *testing.T) {
			app, _ := setup(t)
			resp := do(t, app, http.MethodGet, "/api/v1/jobs/list", nil)

			attest.Equal(t, resp.StatusCode, http.StatusOK)

			var result services.ListJobsResult
			decode(t, resp, &result)
			attest.Equal(t, result.Total, 0)
			attest.Equal(t, len(result.Jobs), 0)
			attest.Equal(t, result.Page, 1)
			attest.Equal(t, result.Limit, 20)
		})

		t.Run("returns all", func(t *testing.T) {
			app, client := setup(t)
			seed(t, client, "Engineer", "Google", "NYC", "linkedin")
			seed(t, client, "Designer", "Apple", "SF", "indeed")

			resp := do(t, app, http.MethodGet, "/api/v1/jobs/list", nil)
			var result services.ListJobsResult
			decode(t, resp, &result)
			attest.Equal(t, result.Total, 2)
			attest.Equal(t, len(result.Jobs), 2)
		})

		t.Run("search by query", func(t *testing.T) {
			app, client := setup(t)
			seed(t, client, "Software Engineer", "Google", "NYC", "linkedin")
			seed(t, client, "Product Designer", "Apple", "SF", "indeed")

			resp := do(t, app, http.MethodGet, "/api/v1/jobs/list?q=engineer", nil)
			var result services.ListJobsResult
			decode(t, resp, &result)
			attest.Equal(t, result.Total, 1)
			attest.Equal(t, result.Jobs[0].Title, "Software Engineer")
		})

		t.Run("filter by company", func(t *testing.T) {
			app, client := setup(t)
			seed(t, client, "Engineer", "Google", "NYC", "linkedin")
			seed(t, client, "Designer", "Apple", "SF", "indeed")

			resp := do(t, app, http.MethodGet, "/api/v1/jobs/list?company=google", nil)
			var result services.ListJobsResult
			decode(t, resp, &result)
			attest.Equal(t, result.Total, 1)
			attest.Equal(t, result.Jobs[0].Company, "Google")
		})

		t.Run("region and hide_senior params", func(t *testing.T) {
			app, client := setup(t)
			j1 := seed(t, client, "Engineer", "Infosys", "Pune", "lever")
			j2 := seed(t, client, "Senior Engineer", "Zomato", "Delhi", "lever")
			seed(t, client, "Engineer", "Google", "NYC", "lever")
			client.Job.UpdateOne(j1).SetRegion("india").SaveX(t.Context())
			client.Job.UpdateOne(j2).SetRegion("india").SetSenior(true).SaveX(t.Context())

			resp := do(t, app, http.MethodGet, "/api/v1/jobs/list?region=india&hide_senior=true", nil)
			var result services.ListJobsResult
			decode(t, resp, &result)
			attest.Equal(t, result.Total, 1)
			attest.Equal(t, result.Jobs[0].Company, "Infosys")
		})

		t.Run("status param", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			seed(t, client, "Designer", "Apple", "SF", "x")
			attest.Equal(t, do(t, app, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), map[string]any{}).StatusCode, http.StatusOK)

			var result services.ListJobsResult
			decode(t, do(t, app, http.MethodGet, "/api/v1/jobs/list?status=any", nil), &result)
			attest.Equal(t, result.Total, 1)
		})

		t.Run("edge only for current user", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			other := client.User.Create().SetEmail("other@x.com").SaveX(t.Context())
			client.Application.Create().SetUserID(other.ID).SetJobID(j.ID).SaveX(t.Context())

			var result services.ListJobsResult
			decode(t, do(t, app, http.MethodGet, "/api/v1/jobs/list", nil), &result)
			attest.Equal(t, len(result.Jobs), 1)
			attest.Equal(t, len(result.Jobs[0].Edges.Applications), 0)
		})

		t.Run("pagination", func(t *testing.T) {
			app, client := setup(t)
			for i := range 5 {
				seed(t, client, fmt.Sprintf("Job %d", i), "Acme", "NY", "web")
			}

			resp := do(t, app, http.MethodGet, "/api/v1/jobs/list?page=2&limit=2", nil)
			var result services.ListJobsResult
			decode(t, resp, &result)
			attest.Equal(t, result.Total, 5)
			attest.Equal(t, len(result.Jobs), 2)
			attest.Equal(t, result.Page, 2)
			attest.Equal(t, result.Limit, 2)
		})
	})

	t.Run("GetJob", func(t *testing.T) {
		t.Run("found", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "linkedin")

			resp := do(t, app, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", j.ID), nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)

			var got ent.Job
			decode(t, resp, &got)
			attest.Equal(t, got.ID, j.ID)
		})

		t.Run("includes application", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			do(t, app, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), map[string]any{})

			var got ent.Job
			decode(t, do(t, app, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", j.ID), nil), &got)
			attest.Equal(t, len(got.Edges.Applications), 1)
			attest.Equal(t, string(got.Edges.Applications[0].Status), "saved")
		})

		t.Run("PATCH removed", func(t *testing.T) {
			app, _ := setup(t)
			resp := do(t, app, http.MethodPatch, "/api/v1/jobs/1", map[string]any{"status": "applied"})
			attest.NotEqual(t, resp.StatusCode, http.StatusOK)
		})

		t.Run("not found", func(t *testing.T) {
			app, _ := setup(t)
			resp := do(t, app, http.MethodGet, "/api/v1/jobs/9999", nil)
			attest.Equal(t, resp.StatusCode, http.StatusNotFound)
		})

		t.Run("invalid id", func(t *testing.T) {
			app, _ := setup(t)
			resp := do(t, app, http.MethodGet, "/api/v1/jobs/abc", nil)
			attest.Equal(t, resp.StatusCode, http.StatusBadRequest)
		})
	})

	t.Run("CreateJob", func(t *testing.T) {
		t.Run("success", func(t *testing.T) {
			app, _ := setup(t)
			body := map[string]any{
				"title":      "Engineer",
				"company":    "Google",
				"url":        "https://google.com/jobs/1",
				"source":     "linkedin",
				"scraped_at": time.Now(),
			}
			resp := do(t, app, http.MethodPost, "/api/v1/jobs/", body)
			attest.Equal(t, resp.StatusCode, http.StatusCreated)

			var got ent.Job
			decode(t, resp, &got)
			attest.Equal(t, got.Title, "Engineer")
			attest.Equal(t, got.Company, "Google")
		})

		t.Run("ignores client-supplied description_html (XSS guard)", func(t *testing.T) {
			app, client := setup(t)
			body := map[string]any{
				"title":            "Engineer",
				"company":          "Google",
				"url":              "https://google.com/jobs/2",
				"source":           "manual",
				"scraped_at":       time.Now(),
				"description_html": `<img src=x onerror="alert(1)">`,
			}
			resp := do(t, app, http.MethodPost, "/api/v1/jobs/", body)
			attest.Equal(t, resp.StatusCode, http.StatusCreated)

			got := client.Job.Query().OnlyX(t.Context())
			attest.Equal(t, got.DescriptionHTML, "")
		})

		t.Run("missing required fields", func(t *testing.T) {
			app, _ := setup(t)
			body := map[string]any{"title": "Engineer"}
			resp := do(t, app, http.MethodPost, "/api/v1/jobs/", body)
			attest.Equal(t, resp.StatusCode, http.StatusBadRequest)
		})

		t.Run("duplicate url", func(t *testing.T) {
			app, client := setup(t)
			seed(t, client, "Engineer", "Google", "NYC", "linkedin")

			body := map[string]any{
				"title":      "Another Engineer",
				"company":    "Google",
				"url":        "https://example.com/Google/Engineer", // same URL as seeded job
				"source":     "indeed",
				"scraped_at": time.Now(),
			}
			resp := do(t, app, http.MethodPost, "/api/v1/jobs/", body)
			attest.Equal(t, resp.StatusCode, http.StatusConflict)
		})
	})

	t.Run("SaveApplication", func(t *testing.T) {
		put := func(t *testing.T, app *fiber.App, id any, body any) (int, string) {
			t.Helper()
			resp := do(t, app, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%v/application", id), body)
			var m map[string]any
			decode(t, resp, &m)
			msg, _ := m["error"].(string)
			if st, ok := m["status"].(string); ok {
				msg = st
			}
			return resp.StatusCode, msg
		}
		t.Run("defaults to saved", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "E", "G", "N", "x")
			code, st := put(t, app, j.ID, map[string]any{})
			attest.Equal(t, code, http.StatusOK)
			attest.Equal(t, st, "saved")
		})
		t.Run("status and notes", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "E", "G", "N", "x")
			code, st := put(t, app, j.ID, map[string]any{"status": "applied", "notes": "hi"})
			attest.Equal(t, code, http.StatusOK)
			attest.Equal(t, st, "applied")
		})
		t.Run("invalid status", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "E", "G", "N", "x")
			code, msg := put(t, app, j.ID, map[string]any{"status": "nope"})
			attest.Equal(t, code, http.StatusBadRequest)
			attest.Equal(t, msg, "status must be one of: saved, applied, interview, offer, rejected")
		})
		t.Run("notes too long", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "E", "G", "N", "x")
			code, msg := put(t, app, j.ID, map[string]any{"notes": strings.Repeat("a", 5001)})
			attest.Equal(t, code, http.StatusBadRequest)
			attest.Equal(t, msg, "notes must be at most 5000 characters")
		})
		t.Run("notes counted in characters", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "E", "G", "N", "x")
			code, _ := put(t, app, j.ID, map[string]any{"notes": strings.Repeat("é", 5000)})
			attest.Equal(t, code, http.StatusOK)
		})
		t.Run("unknown job", func(t *testing.T) {
			app, _ := setup(t)
			code, msg := put(t, app, 9999, map[string]any{})
			attest.Equal(t, code, http.StatusNotFound)
			attest.Equal(t, msg, "job not found")
		})
		t.Run("invalid id", func(t *testing.T) {
			app, _ := setup(t)
			code, _ := put(t, app, "abc", map[string]any{})
			attest.Equal(t, code, http.StatusBadRequest)
		})
	})

	t.Run("DeleteApplication", func(t *testing.T) {
		app, client := setup(t)
		j := seed(t, client, "E", "G", "N", "x")
		path := fmt.Sprintf("/api/v1/jobs/%d/application", j.ID)
		do(t, app, http.MethodPut, path, map[string]any{})
		attest.Equal(t, do(t, app, http.MethodDelete, path, nil).StatusCode, http.StatusNoContent)
		resp := do(t, app, http.MethodDelete, path, nil)
		attest.Equal(t, resp.StatusCode, http.StatusNotFound)
		var m map[string]string
		decode(t, resp, &m)
		attest.Equal(t, m["error"], "application not found")
	})

	t.Run("DeleteJob", func(t *testing.T) {
		t.Run("success", func(t *testing.T) {
			app, client := setup(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "linkedin")

			resp := do(t, app, http.MethodDelete, fmt.Sprintf("/api/v1/jobs/%d", j.ID), nil)
			attest.Equal(t, resp.StatusCode, http.StatusNoContent)
		})

		t.Run("not found", func(t *testing.T) {
			app, _ := setup(t)
			resp := do(t, app, http.MethodDelete, "/api/v1/jobs/9999", nil)
			attest.Equal(t, resp.StatusCode, http.StatusNotFound)
		})
	})
}

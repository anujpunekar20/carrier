package jobs_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/jobs"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/gofiber/fiber/v3"
	"go.akshayshah.org/attest"
)

// setupApp creates an isolated in-memory SQLite DB, mounts the job routes behind
// auth.Session, and returns the Fiber app and the ent client for seeding data.
func setupApp(t *testing.T) (*fiber.App, *ent.Client) {
	t.Helper()

	client := testutil.NewClient(t)
	svc := jobs.NewService(client)
	handler := jobs.NewHandler(svc)

	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	authSvc := auth.NewService(client)
	app.Use(auth.Session(authSvc))
	jobs.RegisterRoutes(app.Group("/api/v1"), handler)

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

// login creates a user with a session and returns its id and cookie header value.
func login(t *testing.T, client *ent.Client, sub string) (int, string) {
	t.Helper()
	u := client.User.Create().SetEmail(sub + "@x.com").SetGoogleSub(sub).SaveX(t.Context())
	token, err := auth.NewService(client).CreateSession(t.Context(), u.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return u.ID, auth.SessionCookie + "=" + token
}

func TestJobHandlers(t *testing.T) {
	t.Run("ListJobs", func(t *testing.T) {
		t.Run("empty", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list", nil)

			attest.Equal(t, resp.StatusCode, http.StatusOK)

			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Total, 0)
			attest.Equal(t, len(result.Jobs), 0)
			attest.Equal(t, result.Page, 1)
			attest.Equal(t, result.Limit, 20)
		})

		t.Run("returns all", func(t *testing.T) {
			app, client := setupApp(t)
			seed(t, client, "Engineer", "Google", "NYC", "linkedin")
			seed(t, client, "Designer", "Apple", "SF", "indeed")

			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list", nil)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Total, 2)
			attest.Equal(t, len(result.Jobs), 2)
		})

		t.Run("search by query", func(t *testing.T) {
			app, client := setupApp(t)
			seed(t, client, "Software Engineer", "Google", "NYC", "linkedin")
			seed(t, client, "Product Designer", "Apple", "SF", "indeed")

			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?q=engineer", nil)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Total, 1)
			attest.Equal(t, result.Jobs[0].Title, "Software Engineer")
		})

		t.Run("filter by company", func(t *testing.T) {
			app, client := setupApp(t)
			seed(t, client, "Engineer", "Google", "NYC", "linkedin")
			seed(t, client, "Designer", "Apple", "SF", "indeed")

			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?company=google", nil)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Total, 1)
			attest.Equal(t, result.Jobs[0].Company, "Google")
		})

		t.Run("region and hide_senior params", func(t *testing.T) {
			app, client := setupApp(t)
			j1 := seed(t, client, "Engineer", "Infosys", "Pune", "lever")
			j2 := seed(t, client, "Senior Engineer", "Zomato", "Delhi", "lever")
			seed(t, client, "Engineer", "Google", "NYC", "lever")
			client.Job.UpdateOne(j1).SetRegion("india").SaveX(t.Context())
			client.Job.UpdateOne(j2).SetRegion("india").SetSenior(true).SaveX(t.Context())

			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?region=india&hide_senior=true", nil)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Total, 1)
			attest.Equal(t, result.Jobs[0].Company, "Infosys")
		})

		t.Run("status param", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			seed(t, client, "Designer", "Apple", "SF", "x")
			attest.Equal(t, testutil.DoAs(t, app, ck, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), map[string]any{}).StatusCode, http.StatusOK)

			var result jobs.ListJobsResult
			testutil.Decode(t, testutil.DoAs(t, app, ck, http.MethodGet, "/api/v1/jobs/list?status=any", nil), &result)
			attest.Equal(t, result.Total, 1)
		})

		t.Run("FitAnonymous", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?sort=fit", nil)

			attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
			b, err := io.ReadAll(resp.Body)
			attest.Ok(t, err)
			attest.Equal(t, string(b), `{"error":"sign in required"}`)
		})

		t.Run("FitWithoutResume", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			seed(t, client, "Engineer", "Google", "NYC", "x")
			seed(t, client, "Designer", "Apple", "SF", "x")

			resp := testutil.DoAs(t, app, ck, http.MethodGet, "/api/v1/jobs/list?sort=fit", nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, titles(result.Jobs), []string{"Designer", "Engineer"})
			attest.Equal(t, result.Sort, "")
		})

		t.Run("UnknownSort", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?sort=x", nil)

			attest.Equal(t, resp.StatusCode, http.StatusOK)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Sort, "")
		})

		// SQLite has no <=>, so ranking by fit here would also fail the request.
		t.Run("ResumeWithoutFitSort", func(t *testing.T) {
			app, client := setupApp(t)
			uid, ck := login(t, client, "a")
			client.Resume.Create().
				SetUserID(uid).
				SetText("resume").
				SetEmbedding(vector(1)).
				ExecX(t.Context())
			near := seed(t, client, "near", "Apple", "SF", "x")
			far := seed(t, client, "far", "Google", "NYC", "x")
			embed(t, client, far, vector(0, 1))
			embed(t, client, near, vector(1))

			for _, query := range []string{"", "?sort=", "?sort=x", "?sort=FIT"} {
				resp := testutil.DoAs(t, app, ck, http.MethodGet, "/api/v1/jobs/list"+query, nil)
				attest.Equal(t, resp.StatusCode, http.StatusOK)
				var result jobs.ListJobsResult
				testutil.Decode(t, resp, &result)
				attest.Equal(t, titles(result.Jobs), []string{"far", "near"})
				attest.Equal(t, result.Sort, "")
			}
		})

		t.Run("LogsFailure", func(t *testing.T) {
			app, client := setupApp(t)
			var logged bytes.Buffer
			output := log.Writer()
			log.SetOutput(&logged)
			t.Cleanup(func() { log.SetOutput(output) })
			attest.Ok(t, client.Close())

			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list", nil)

			attest.Equal(t, resp.StatusCode, http.StatusInternalServerError)
			attest.True(t, strings.Contains(logged.String(), "list jobs: *errors.errorString"))
		})

		t.Run("edge only for current user", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "me")
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			other, _ := login(t, client, "other")
			client.Application.Create().SetUserID(other).SetJobID(j.ID).SaveX(t.Context())

			var result jobs.ListJobsResult
			testutil.Decode(t, testutil.DoAs(t, app, ck, http.MethodGet, "/api/v1/jobs/list", nil), &result)
			attest.Equal(t, len(result.Jobs), 1)
			attest.Equal(t, len(result.Jobs[0].Edges.Applications), 0)
		})

		t.Run("pagination", func(t *testing.T) {
			app, client := setupApp(t)
			for i := range 5 {
				seed(t, client, fmt.Sprintf("Job %d", i), "Acme", "NY", "web")
			}

			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?page=2&limit=2", nil)
			var result jobs.ListJobsResult
			testutil.Decode(t, resp, &result)
			attest.Equal(t, result.Total, 5)
			attest.Equal(t, len(result.Jobs), 2)
			attest.Equal(t, result.Page, 2)
			attest.Equal(t, result.Limit, 2)
		})
	})

	t.Run("ListJobs/SearchTextLimit", func(t *testing.T) {
		app, client := setupApp(t)
		seed(t, client, "Engineer", "Google", "NYC", "x")
		for _, field := range []string{"q", "company", "location"} {
			for text, want := range map[string]int{
				strings.Repeat("語", 200): http.StatusOK,
				strings.Repeat("語", 201): http.StatusBadRequest,
			} {
				resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?"+field+"="+url.QueryEscape(text), nil)
				attest.Equal(t, resp.StatusCode, want, attest.Sprint(field))
				if want == http.StatusBadRequest {
					b, err := io.ReadAll(resp.Body)
					attest.Ok(t, err)
					attest.Equal(t, string(b), `{"error":"search text must be at most 200 characters"}`)
				}
			}
		}
	})

	t.Run("GetJob", func(t *testing.T) {
		t.Run("found", func(t *testing.T) {
			app, client := setupApp(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "linkedin")

			resp := testutil.Do(t, app, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", j.ID), nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)

			var got ent.Job
			testutil.Decode(t, resp, &got)
			attest.Equal(t, got.ID, j.ID)
		})

		t.Run("includes application", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			testutil.DoAs(t, app, ck, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), map[string]any{})

			var got ent.Job
			testutil.Decode(t, testutil.DoAs(t, app, ck, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", j.ID), nil), &got)
			attest.Equal(t, len(got.Edges.Applications), 1)
			attest.Equal(t, string(got.Edges.Applications[0].Status), "saved")
		})

		t.Run("PATCH removed", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodPatch, "/api/v1/jobs/1", map[string]any{"status": "applied"})
			attest.NotEqual(t, resp.StatusCode, http.StatusOK)
		})

		t.Run("not found", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/9999", nil)
			attest.Equal(t, resp.StatusCode, http.StatusNotFound)
		})

		t.Run("invalid id", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/abc", nil)
			attest.Equal(t, resp.StatusCode, http.StatusBadRequest)
		})
	})

	t.Run("SaveApplication", func(t *testing.T) {
		put := func(t *testing.T, app *fiber.App, ck string, id any, body any) (int, string) {
			t.Helper()
			resp := testutil.DoAs(t, app, ck, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%v/application", id), body)
			var m map[string]any
			testutil.Decode(t, resp, &m)
			msg, _ := m["error"].(string)
			if st, ok := m["status"].(string); ok {
				msg = st
			}
			return resp.StatusCode, msg
		}
		t.Run("defaults to saved", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "E", "G", "N", "x")
			code, st := put(t, app, ck, j.ID, map[string]any{})
			attest.Equal(t, code, http.StatusOK)
			attest.Equal(t, st, "saved")
		})
		t.Run("status and notes", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "E", "G", "N", "x")
			code, st := put(t, app, ck, j.ID, map[string]any{"status": "applied", "notes": "hi"})
			attest.Equal(t, code, http.StatusOK)
			attest.Equal(t, st, "applied")
		})
		t.Run("invalid status", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "E", "G", "N", "x")
			code, msg := put(t, app, ck, j.ID, map[string]any{"status": "nope"})
			attest.Equal(t, code, http.StatusBadRequest)
			attest.Equal(t, msg, "status must be one of: saved, applied, interview, offer, rejected")
		})
		t.Run("notes too long", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "E", "G", "N", "x")
			code, msg := put(t, app, ck, j.ID, map[string]any{"notes": strings.Repeat("a", 5001)})
			attest.Equal(t, code, http.StatusBadRequest)
			attest.Equal(t, msg, "notes must be at most 5000 characters")
		})
		t.Run("notes counted in characters", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			j := seed(t, client, "E", "G", "N", "x")
			code, _ := put(t, app, ck, j.ID, map[string]any{"notes": strings.Repeat("é", 5000)})
			attest.Equal(t, code, http.StatusOK)
		})
		t.Run("unknown job", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			code, msg := put(t, app, ck, 9999, map[string]any{})
			attest.Equal(t, code, http.StatusNotFound)
			attest.Equal(t, msg, "job not found")
		})
		t.Run("invalid id", func(t *testing.T) {
			app, client := setupApp(t)
			_, ck := login(t, client, "a")
			code, _ := put(t, app, ck, "abc", map[string]any{})
			attest.Equal(t, code, http.StatusBadRequest)
		})
	})

	// The user or the job can be deleted while the request is under way.
	t.Run("SaveApplication/DeletedMeanwhile", func(t *testing.T) {
		for name, tc := range map[string]struct {
			remove func(context.Context, *ent.Client)
			status int
			answer string
		}{
			"User": {
				func(ctx context.Context, c *ent.Client) { c.User.Delete().ExecX(ctx) },
				http.StatusUnauthorized,
				`{"error":"sign in required"}`,
			},
			"Job": {
				func(ctx context.Context, c *ent.Client) { c.Job.Delete().ExecX(ctx) },
				http.StatusNotFound,
				`{"error":"job not found"}`,
			},
		} {
			t.Run(name, func(t *testing.T) {
				app, client := setupApp(t)
				_, cookie := login(t, client, "a")
				j := seed(t, client, "Engineer", "Google", "NYC", "linkedin")
				client.Application.Use(func(next ent.Mutator) ent.Mutator {
					return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
						tc.remove(ctx, client)
						return next.Mutate(ctx, m)
					})
				})

				resp := testutil.DoAs(t, app, cookie, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), nil)

				attest.Equal(t, resp.StatusCode, tc.status)
				answer, err := io.ReadAll(resp.Body)
				attest.Ok(t, err)
				attest.Equal(t, string(answer), tc.answer)
				attest.Equal(t, client.Application.Query().CountX(t.Context()), 0)
			})
		}
	})

	t.Run("SaveApplication/EmptyBody", func(t *testing.T) {
		app, client := setupApp(t)
		_, ck := login(t, client, "a")
		j := seed(t, client, "E", "G", "N", "x")
		resp := testutil.DoAs(t, app, ck, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), nil)
		attest.Equal(t, resp.StatusCode, http.StatusOK)
		var m map[string]any
		testutil.Decode(t, resp, &m)
		attest.Equal(t, m["status"], "saved")
	})

	t.Run("DeleteApplication", func(t *testing.T) {
		app, client := setupApp(t)
		_, ck := login(t, client, "a")
		j := seed(t, client, "E", "G", "N", "x")
		path := fmt.Sprintf("/api/v1/jobs/%d/application", j.ID)
		testutil.DoAs(t, app, ck, http.MethodPut, path, map[string]any{})
		attest.Equal(t, testutil.DoAs(t, app, ck, http.MethodDelete, path, nil).StatusCode, http.StatusNoContent)
		resp := testutil.DoAs(t, app, ck, http.MethodDelete, path, nil)
		attest.Equal(t, resp.StatusCode, http.StatusNotFound)
		var m map[string]string
		testutil.Decode(t, resp, &m)
		attest.Equal(t, m["error"], "application not found")
	})

	t.Run("Auth", func(t *testing.T) {
		const signIn = `{"error":"sign in required"}`
		body := func(t *testing.T, resp *http.Response) string {
			t.Helper()
			b, _ := io.ReadAll(resp.Body)
			return string(b)
		}
		// savedByOther seeds a job that another user has saved.
		savedByOther := func(t *testing.T) (*fiber.App, *ent.Client, *ent.Job) {
			t.Helper()
			app, client := setupApp(t)
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			other, _ := login(t, client, "other")
			client.Application.Create().SetUserID(other).SetJobID(j.ID).SetNotes("secret").SaveX(t.Context())
			return app, client, j
		}

		t.Run("List/AnonymousNoEdge", func(t *testing.T) {
			app, _, _ := savedByOther(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list", nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
			attest.False(t, strings.Contains(body(t, resp), `"applications"`))
		})
		t.Run("Get/AnonymousNoEdge", func(t *testing.T) {
			app, _, j := savedByOther(t)
			resp := testutil.Do(t, app, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", j.ID), nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
			attest.False(t, strings.Contains(body(t, resp), `"applications"`))
		})
		t.Run("List/UnknownCookieIsAnonymous", func(t *testing.T) {
			app, _, _ := savedByOther(t)
			resp := testutil.DoAs(t, app, "session=bogus", http.MethodGet, "/api/v1/jobs/list", nil)
			attest.Equal(t, resp.StatusCode, http.StatusOK)
		})
		t.Run("List/StatusAnonymous401", func(t *testing.T) {
			app, _ := setupApp(t)
			resp := testutil.Do(t, app, http.MethodGet, "/api/v1/jobs/list?status=any", nil)
			attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
			attest.Equal(t, body(t, resp), signIn)
		})
		t.Run("SaveApplication/Anonymous401", func(t *testing.T) {
			app, _, j := savedByOther(t)
			resp := testutil.Do(t, app, http.MethodPut, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), map[string]any{})
			attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
			attest.Equal(t, body(t, resp), signIn)
		})
		t.Run("DeleteApplication/Anonymous401", func(t *testing.T) {
			app, _, j := savedByOther(t)
			resp := testutil.Do(t, app, http.MethodDelete, fmt.Sprintf("/api/v1/jobs/%d/application", j.ID), nil)
			attest.Equal(t, resp.StatusCode, http.StatusUnauthorized)
			attest.Equal(t, body(t, resp), signIn)
		})
		t.Run("CrossUser", func(t *testing.T) {
			app, client := setupApp(t)
			_, a := login(t, client, "a")
			_, b := login(t, client, "b")
			j := seed(t, client, "Engineer", "Google", "NYC", "x")
			path := fmt.Sprintf("/api/v1/jobs/%d", j.ID)
			attest.Equal(t, testutil.DoAs(t, app, a, http.MethodPut, path+"/application", map[string]any{"notes": "mine"}).StatusCode, http.StatusOK)

			resp := testutil.DoAs(t, app, b, http.MethodGet, path, nil)
			attest.False(t, strings.Contains(body(t, resp), `"applications"`))
			var list jobs.ListJobsResult
			testutil.Decode(t, testutil.DoAs(t, app, b, http.MethodGet, "/api/v1/jobs/list?status=any", nil), &list)
			attest.Equal(t, len(list.Jobs), 0)
			attest.Equal(t, testutil.DoAs(t, app, b, http.MethodDelete, path+"/application", nil).StatusCode, http.StatusNotFound)
			attest.Equal(t, client.Application.Query().CountX(t.Context()), 1)
		})
		t.Run("JobWriteRoutesRemoved", func(t *testing.T) {
			app, _ := setupApp(t)
			for _, r := range [][2]string{{http.MethodPost, "/api/v1/jobs"}, {http.MethodDelete, "/api/v1/jobs/1"}} {
				code := testutil.Do(t, app, r[0], r[1], nil).StatusCode
				attest.True(t, code >= 400 && code != http.StatusUnauthorized)
			}
		})
	})
}

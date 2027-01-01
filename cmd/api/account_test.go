package main

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/config"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

// Two devices delete the account while it is in use. Whatever comes first, every
// request gets a clear answer and nothing of the account is left.
func TestDeleteAccountAtOnce(t *testing.T) {
	client := testutil.NewPostgres(t)
	ctx := t.Context()
	jobIDs := make([]int, 4)
	for i := range jobIDs {
		jobIDs[i] = client.Job.Create().
			SetTitle("Go Dev").
			SetCompany("Acme").
			SetURL(fmt.Sprintf("https://example.com/%d", i)).
			SetSource("x").
			SetScrapedAt(time.Now()).
			SaveX(ctx).ID
	}
	kept := login(t, client, "kept@x.com")
	keptID := client.User.Query().OnlyX(ctx).ID
	client.Application.Create().SetUserID(keptID).SetJobID(jobIDs[0]).ExecX(ctx)

	type request struct {
		method, path string
		body         any
	}
	remove := request{http.MethodDelete, "/api/v1/auth/me", nil}
	requests := make([]request, 0, 20)
	requests = append(requests,
		remove,
		remove,
		request{http.MethodGet, "/api/v1/auth/me", nil},
		request{http.MethodGet, "/api/v1/jobs/list?status=any&sort=fit", nil},
		request{http.MethodPut, "/api/v1/resume", map[string]string{"text": "my resume"}},
		request{http.MethodDelete, "/api/v1/resume", nil},
	)
	for _, id := range jobIDs { // the first is saved already
		path := fmt.Sprintf("/api/v1/jobs/%d/application", id)
		requests = append(requests,
			request{http.MethodPut, path, map[string]string{"notes": "my notes"}},
			request{http.MethodPut, path, map[string]string{"status": "applied"}},
			request{http.MethodDelete, path, nil},
		)
	}

	for round := range 30 {
		app := newApp(config.Config{AppURL: "http://app.test"}, client) // new request limits
		cookie := login(t, client, "a@x.com")
		id, _, err := auth.NewService(client).SessionUser(ctx, cookie[len(auth.SessionCookie)+1:])
		attest.Ok(t, err)
		client.Application.Create().SetUserID(id).SetJobID(jobIDs[0]).ExecX(ctx)

		type answer struct {
			request
			status int
		}
		answers := make(chan answer, len(requests))
		for i, r := range requests {
			go func() {
				if r == remove {
					time.Sleep(time.Duration(round) * 200 * time.Microsecond)
				} else {
					time.Sleep(time.Duration(i) * 200 * time.Microsecond)
				}
				status := 0
				defer func() { answers <- answer{r, status} }() // also if DoAs stops the test
				path := r.path
				if r == remove {
					path += fmt.Sprintf("?id=%d", id)
				}
				status = testutil.DoAs(t, app, cookie, r.method, path, r.body).StatusCode
			}()
		}
		for range requests {
			a := <-answers
			ok := a.status/100 == 2 || a.status == http.StatusUnauthorized || a.status == http.StatusNotFound ||
				a.path == "/api/v1/resume" && (a.status == http.StatusConflict || a.status == http.StatusServiceUnavailable) // no Voyage key
			attest.True(t, ok, attest.Sprintf("%s %s: %d", a.method, a.path, a.status))
		}

		attest.Equal(t, client.User.Query().OnlyX(ctx).ID, keptID)
		attest.Equal(t, client.Session.Query().OnlyX(ctx).UserID, keptID)
		attest.Equal(t, client.Application.Query().OnlyX(ctx).UserID, keptID)
		attest.Equal(t, client.Resume.Query().CountX(ctx), 0)
	}
	resp := testutil.DoAs(t, newApp(config.Config{AppURL: "http://app.test"}, client), kept, http.MethodGet, "/api/v1/auth/me", nil)
	attest.Equal(t, resp.StatusCode, http.StatusOK)
}

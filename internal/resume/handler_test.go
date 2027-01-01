package resume_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	entresume "github.com/anujpunekar20/carrier/internal/ent/resume"
	"github.com/anujpunekar20/carrier/internal/middleware"
	"github.com/anujpunekar20/carrier/internal/resume"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/gofiber/fiber/v3"
	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
	"go.akshayshah.org/attest"
)

const path = "/api/v1/resume"

// fakeEmbed returns a different vector on every call, starting with the call number.
type fakeEmbed struct {
	calls  int
	kind   voyage.InputType
	texts  []string
	limit  time.Duration // time left on the last call's context
	err    error
	during func() // runs once, while the next call is waiting on "Voyage"
}

func (f *fakeEmbed) embed(ctx context.Context, kind voyage.InputType, texts []string) ([][]float32, error) {
	f.calls++
	call := f.calls
	f.kind = kind
	f.texts = texts
	if deadline, ok := ctx.Deadline(); ok {
		f.limit = time.Until(deadline)
	}
	if during := f.during; during != nil {
		f.during = nil // a save made by during must not run it again
		during()
	}
	if f.err != nil {
		return nil, f.err
	}
	v := make([]float32, voyage.Dimensions)
	v[0] = float32(call)
	return [][]float32{v}, nil
}

func newApp(client *ent.Client, embed voyage.EmbedFunc) *fiber.App {
	return serve(client, resume.NewService(client, embed))
}

func serve(client *ent.Client, svc *resume.Service) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Use(auth.Session(auth.NewService(client)))
	resume.RegisterRoutes(app.Group("/api/v1"), resume.NewHandler(svc))
	return app
}

func setup(t *testing.T) (*fiber.App, *ent.Client, *fakeEmbed) {
	t.Helper()
	client := testutil.NewClient(t)
	f := &fakeEmbed{}
	return newApp(client, f.embed), client, f
}

// login creates a user with a session and returns its id and cookie header value.
func login(t *testing.T, client *ent.Client, sub string) (int, string) {
	t.Helper()
	u := client.User.Create().
		SetEmail(sub + "@x.com").
		SetGoogleSub(sub).
		SaveX(t.Context())
	token, err := auth.NewService(client).CreateSession(t.Context(), u.ID)
	attest.Ok(t, err)
	return u.ID, auth.SessionCookie + "=" + token
}

type body struct {
	Text      string    `json:"text"`
	UpdatedAt time.Time `json:"updated_at"`
	Error     string    `json:"error"`
}

func do(t *testing.T, app *fiber.App, cookie, method string, in any) (int, body) {
	t.Helper()
	resp := testutil.DoAs(t, app, cookie, method, path, in)
	defer resp.Body.Close() //nolint:errcheck
	var out body
	if resp.StatusCode != http.StatusNoContent {
		testutil.Decode(t, resp, &out)
	}
	return resp.StatusCode, out
}

func put(t *testing.T, app *fiber.App, cookie, text string) (int, body) {
	t.Helper()
	return do(t, app, cookie, http.MethodPut, map[string]string{"text": text})
}

// captureLog redirects the standard logger to the returned buffer for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	output := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(output) })
	return &logged
}

func stored(t *testing.T, client *ent.Client, uid int) *ent.Resume {
	t.Helper()
	return client.Resume.Query().
		Where(entresume.UserID(uid)).
		OnlyX(t.Context())
}

func TestResumeHandlers(t *testing.T) {
	t.Run("NeverCached", func(t *testing.T) {
		app, client, _ := setup(t)
		_, cookie := login(t, client, "a")

		for _, tc := range []struct {
			cookie, method string
			in             any
			status         int
		}{
			{"", http.MethodGet, nil, http.StatusUnauthorized},
			{cookie, http.MethodGet, nil, http.StatusNotFound},
			{cookie, http.MethodPut, "not an object", http.StatusBadRequest},
			{cookie, http.MethodPut, map[string]string{"text": "text"}, http.StatusOK},
			{cookie, http.MethodGet, nil, http.StatusOK},
			{cookie, http.MethodPost, nil, http.StatusMethodNotAllowed},
			{cookie, http.MethodDelete, nil, http.StatusNoContent},
		} {
			resp := testutil.DoAs(t, app, tc.cookie, tc.method, path, tc.in)
			_ = resp.Body.Close()
			attest.Equal(t, resp.StatusCode, tc.status)
			attest.Equal(t, resp.Header.Get("Cache-Control"), "no-store")
		}
	})

	t.Run("RequiresSignIn", func(t *testing.T) {
		app, _, f := setup(t)

		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			status, out := do(t, app, "", method, nil)
			attest.Equal(t, status, http.StatusUnauthorized)
			attest.Equal(t, out.Error, "sign in required")
		}
		attest.Equal(t, f.calls, 0)
	})

	t.Run("SaveAndGet", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		const want = "Go developer\n\n  - Postgres\t<b>5 years</b>"

		status, saved := put(t, app, cookie, " \n\t"+want+"\n\n ")
		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, saved.Text, want)
		attest.False(t, saved.UpdatedAt.IsZero())

		status, got := do(t, app, cookie, http.MethodGet, nil)
		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, got.Text, want)
		attest.True(t, got.UpdatedAt.Equal(saved.UpdatedAt))

		attest.Equal(t, f.kind, voyage.Query)
		attest.Equal(t, f.texts, []string{want})
		attest.True(t, f.limit > 15*time.Second && f.limit <= 20*time.Second)
		attest.Equal(t, stored(t, client, uid).Embedding.Slice()[0], float32(1))
	})

	t.Run("Replaces", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		put(t, app, cookie, "first")
		before := stored(t, client, uid)

		status, saved := put(t, app, cookie, "second")

		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, saved.Text, "second")
		after := stored(t, client, uid) // OnlyX: still one row
		attest.Equal(t, after.Text, "second")
		attest.Equal(t, after.Embedding.Slice()[0], float32(2))
		attest.True(t, after.UpdatedAt.After(before.UpdatedAt))
		attest.Equal(t, f.calls, 2)
	})

	t.Run("RejectsInvalid", func(t *testing.T) {
		app, client, f := setup(t)
		_, cookie := login(t, client, "a")

		for text, want := range map[string]string{
			"\n\t":                     "resume text is required",
			strings.Repeat("é", 20001): "resume must be at most 20000 characters",
		} {
			status, out := put(t, app, cookie, text)
			attest.Equal(t, status, http.StatusBadRequest)
			attest.Equal(t, out.Error, want)
		}
		status, out := do(t, app, cookie, http.MethodPut, "not an object")
		attest.Equal(t, status, http.StatusBadRequest)
		attest.Equal(t, out.Error, "invalid request body")
		attest.Equal(t, f.calls, 0)

		// The limit counts runes, after trimming.
		status, _ = put(t, app, cookie, "  "+strings.Repeat("é", 20000)+"  ")
		attest.Equal(t, status, http.StatusOK)
	})

	t.Run("UnchangedSkipsVoyage", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		_, first := put(t, app, cookie, "same")

		status, second := put(t, app, cookie, "  same\n")
		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, second.Text, "same")
		attest.True(t, second.UpdatedAt.Equal(first.UpdatedAt))
		attest.Equal(t, f.calls, 1)

		// Still 200 when no key is configured.
		status, _ = put(t, newApp(client, nil), cookie, "same")
		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, stored(t, client, uid).Embedding.Slice()[0], float32(1))
	})

	t.Run("VoyageFailureKeepsOldResume", func(t *testing.T) {
		for name, failure := range map[string]error{
			"error":   errors.New("voyage: unexpected status 500"),
			"timeout": context.DeadlineExceeded,
		} {
			t.Run(name, func(t *testing.T) {
				app, client, f := setup(t)
				uid, cookie := login(t, client, "a")
				put(t, app, cookie, "first")
				before := stored(t, client, uid)
				f.err = failure
				logged := captureLog(t)

				status, out := put(t, app, cookie, "private replacement text")

				attest.Equal(t, status, http.StatusBadGateway)
				attest.Equal(t, out.Error, "matching service unavailable, please try again")
				_, got := do(t, app, cookie, http.MethodGet, nil)
				attest.Equal(t, got.Text, "first")
				after := stored(t, client, uid)
				attest.Equal(t, after.Embedding.Slice(), before.Embedding.Slice())
				attest.True(t, after.UpdatedAt.Equal(before.UpdatedAt))
				attest.Equal(t, strings.Count(logged.String(), failure.Error()), 1)
				attest.False(t, strings.Contains(logged.String(), "private replacement text"))
			})
		}
	})

	t.Run("CancelledCallerIsNotLogged", func(t *testing.T) {
		app, client, f := setup(t)
		_, cookie := login(t, client, "a")
		logged := captureLog(t)
		f.err = fmt.Errorf("voyage: %w", context.Canceled)

		put(t, app, cookie, "text")

		attest.Equal(t, logged.String(), "")
	})

	t.Run("NotConfigured", func(t *testing.T) {
		client := testutil.NewClient(t)
		app := newApp(client, nil)
		_, cookie := login(t, client, "a")

		status, out := put(t, app, cookie, "text")

		attest.Equal(t, status, http.StatusServiceUnavailable)
		attest.Equal(t, out.Error, "resume matching is not configured")
		attest.Equal(t, client.Resume.Query().CountX(t.Context()), 0)
	})

	t.Run("DatabaseFailure", func(t *testing.T) {
		app, client, _ := setup(t)
		logged := captureLog(t)
		_, cookie := login(t, client, "a")
		client.Resume.Use(func(ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(context.Context, ent.Mutation) (ent.Value, error) {
				return nil, &pq.Error{Code: "22P02", Message: "bad value: private resume text"}
			})
		})

		status, out := put(t, app, cookie, "private resume text")

		attest.Equal(t, status, http.StatusInternalServerError)
		attest.Equal(t, out.Error, "internal server error")
		attest.True(t, strings.Contains(logged.String(), "save resume: SQLSTATE 22P02"))
		attest.False(t, strings.Contains(logged.String(), "private"))
		// The only connection is free again: the failed save left no transaction open.
		status, _ = do(t, app, cookie, http.MethodGet, nil)
		attest.Equal(t, status, http.StatusNotFound)
	})

	t.Run("CancelledCallerWritesNothing", func(t *testing.T) {
		client := testutil.NewClient(t)
		uid, _ := login(t, client, "a")
		ctx, cancel := context.WithCancel(t.Context())
		svc := resume.NewService(client, func(context.Context, voyage.InputType, []string) ([][]float32, error) {
			cancel() // the caller goes away while Voyage is answering
			return [][]float32{make([]float32, voyage.Dimensions)}, nil
		})

		_, err := svc.Save(ctx, uid, "text")

		attest.ErrorIs(t, err, context.Canceled)
		attest.Equal(t, client.Resume.Query().CountX(t.Context()), 0)
	})

	t.Run("Delete", func(t *testing.T) {
		app, client, _ := setup(t)
		_, cookie := login(t, client, "a")
		put(t, app, cookie, "text")

		status, _ := do(t, app, cookie, http.MethodDelete, nil)
		attest.Equal(t, status, http.StatusNoContent)

		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			status, out := do(t, app, cookie, method, nil)
			attest.Equal(t, status, http.StatusNotFound)
			attest.Equal(t, out.Error, "resume not found")
		}
	})

	t.Run("UsersAreIsolated", func(t *testing.T) {
		app, client, _ := setup(t)
		aid, a := login(t, client, "a")
		_, b := login(t, client, "b")
		put(t, app, a, "A's resume")

		status, out := do(t, app, b, http.MethodGet, nil)
		attest.Equal(t, status, http.StatusNotFound)
		attest.Equal(t, out.Text, "")

		status, _ = do(t, app, b, http.MethodDelete, nil)
		attest.Equal(t, status, http.StatusNotFound)

		// A user_id in the body is ignored.
		status, _ = do(t, app, b, http.MethodPut, map[string]any{"text": "B's resume", "user_id": aid})
		attest.Equal(t, status, http.StatusOK)
		status, _ = do(t, app, b, http.MethodDelete, nil)
		attest.Equal(t, status, http.StatusNoContent)

		status, out = do(t, app, a, http.MethodGet, nil)
		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, out.Text, "A's resume")
	})

	t.Run("JSONHidesResumeRev", func(t *testing.T) {
		raw, err := json.Marshal(ent.User{ResumeRev: 7})
		attest.Ok(t, err)
		attest.False(t, strings.Contains(strings.ToLower(string(raw)), "rev"))
	})

	t.Run("JSONHidesResume", func(t *testing.T) {
		raw, err := json.Marshal(ent.Resume{
			Text:      "secret resume",
			Embedding: pgvector.NewVector([]float32{0.125}),
		})
		attest.Ok(t, err)
		attest.False(t, strings.Contains(string(raw), "secret"))
		attest.False(t, strings.Contains(string(raw), "0.125"))
	})
}

// Each case changes the resume while a save is waiting on Voyage. That save must
// answer 409 and leave the later change alone.
func TestSupersededSave(t *testing.T) {
	const conflict = "Your resume changed while this was saving. Please try again."

	// pending saves "slow" and runs during while its embedding is pending.
	pending := func(t *testing.T, app *fiber.App, f *fakeEmbed, cookie string, during func()) {
		t.Helper()
		f.during = during
		status, out := put(t, app, cookie, "slow")
		attest.Equal(t, status, http.StatusConflict)
		attest.Equal(t, out.Error, conflict)
		attest.Equal(t, out.Text, "")
	}
	missing := func(t *testing.T, app *fiber.App, cookie string) {
		t.Helper()
		status, _ := do(t, app, cookie, http.MethodGet, nil)
		attest.Equal(t, status, http.StatusNotFound)
	}

	t.Run("ByDelete", func(t *testing.T) {
		app, client, f := setup(t)
		_, cookie := login(t, client, "a")
		put(t, app, cookie, "old")

		var deleted int
		pending(t, app, f, cookie, func() {
			deleted, _ = do(t, app, cookie, http.MethodDelete, nil)
		})

		attest.Equal(t, deleted, http.StatusNoContent)
		missing(t, app, cookie)
	})

	t.Run("ByDeleteOfNothing", func(t *testing.T) {
		app, client, f := setup(t)
		_, cookie := login(t, client, "a")

		var deleted int
		pending(t, app, f, cookie, func() {
			deleted, _ = do(t, app, cookie, http.MethodDelete, nil)
		})

		attest.Equal(t, deleted, http.StatusNotFound)
		missing(t, app, cookie)

		// Only the pending save was cancelled: the next one works.
		status, _ := put(t, app, cookie, "slow")
		attest.Equal(t, status, http.StatusOK)
	})

	// Before the save's first write, and while it waits for its embedding.
	t.Run("ByAccountDeletion", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		svc := auth.NewService(client)
		pending(t, app, f, cookie, func() { attest.Ok(t, svc.DeleteUser(t.Context(), uid)) })
		attest.Equal(t, client.Resume.Query().CountX(t.Context()), 0)

		_, err := resume.NewService(client, f.embed).Save(t.Context(), uid, "late")
		attest.ErrorIs(t, err, resume.ErrSuperseded)
		attest.Equal(t, f.calls, 1)
		attest.Equal(t, client.Resume.Query().CountX(t.Context()), 0)
	})

	t.Run("BySaveThenDelete", func(t *testing.T) {
		app, client, f := setup(t)
		_, cookie := login(t, client, "a")

		var saved, deleted int
		pending(t, app, f, cookie, func() {
			saved, _ = put(t, app, cookie, "newer")
			deleted, _ = do(t, app, cookie, http.MethodDelete, nil)
		})

		attest.Equal(t, saved, http.StatusOK)
		attest.Equal(t, deleted, http.StatusNoContent)
		missing(t, app, cookie)
	})

	t.Run("ByNewerSave", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")

		var saved int
		pending(t, app, f, cookie, func() {
			saved, _ = put(t, app, cookie, "newer")
		})

		attest.Equal(t, saved, http.StatusOK)
		got := stored(t, client, uid)
		attest.Equal(t, got.Text, "newer")
		attest.Equal(t, got.Embedding.Slice()[0], float32(2)) // the newer save's own vector
	})

	t.Run("BySavingCurrentText", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		put(t, app, cookie, "current")

		var saved int
		pending(t, app, f, cookie, func() {
			saved, _ = put(t, app, cookie, "current")
		})

		attest.Equal(t, saved, http.StatusOK)
		attest.Equal(t, stored(t, client, uid).Text, "current")
		attest.Equal(t, f.calls, 2) // the unchanged save made no call
	})

	t.Run("ByFailedSave", func(t *testing.T) {
		app, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		put(t, app, cookie, "previous")

		var failed int
		pending(t, app, f, cookie, func() {
			f.err = errors.New("voyage: unexpected status 500")
			failed, _ = put(t, app, cookie, "newer")
			f.err = nil
		})

		attest.Equal(t, failed, http.StatusBadGateway)
		got := stored(t, client, uid)
		attest.Equal(t, got.Text, "previous")
		attest.Equal(t, got.Embedding.Slice()[0], float32(1))
	})

	t.Run("NotByAnotherUser", func(t *testing.T) {
		app, client, f := setup(t)
		_, a := login(t, client, "a")
		_, b := login(t, client, "b")

		var saved, deleted int
		f.during = func() {
			saved, _ = put(t, app, b, "B's resume")
			deleted, _ = do(t, app, b, http.MethodDelete, nil)
		}
		status, _ := put(t, app, a, "A's resume")

		attest.Equal(t, status, http.StatusOK)
		attest.Equal(t, saved, http.StatusOK)
		attest.Equal(t, deleted, http.StatusNoContent)
	})
}

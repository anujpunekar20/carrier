package auth_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/pgvector/pgvector-go"
	"go.akshayshah.org/attest"
)

func authSetup(t *testing.T) (*auth.Service, *ent.Client) {
	t.Helper()
	client := testutil.NewClient(t)
	return auth.NewService(client), client
}

func newUser(t *testing.T, client *ent.Client, email string) *ent.User {
	t.Helper()
	return client.User.Create().SetEmail(email).SaveX(t.Context())
}

// fill gives the user a second session, a saved job and a resume.
func fill(t *testing.T, client *ent.Client, userID, jobID int) {
	t.Helper()
	_, err := auth.NewService(client).CreateSession(t.Context(), userID)
	attest.Ok(t, err)
	client.Application.Create().
		SetUserID(userID).
		SetJobID(jobID).
		SetNotes("my notes").
		ExecX(t.Context())
	client.Resume.Create().
		SetUserID(userID).
		SetText("my resume").
		SetEmbedding(pgvector.NewVector(make([]float32, 1024))).
		ExecX(t.Context())
}

// owners returns whose each session, application and resume is.
func owners(t *testing.T, client *ent.Client) (sessions, applications, resumes []int) {
	t.Helper()
	for _, row := range client.Session.Query().AllX(t.Context()) {
		sessions = append(sessions, row.UserID)
	}
	for _, row := range client.Application.Query().AllX(t.Context()) {
		applications = append(applications, row.UserID)
	}
	for _, row := range client.Resume.Query().AllX(t.Context()) {
		resumes = append(resumes, row.UserID)
	}
	return sessions, applications, resumes
}

// testDeleteUser also runs on Postgres, where a migration set the cascades.
func testDeleteUser(t *testing.T, svc *auth.Service, client *ent.Client) {
	t.Helper()
	ctx := t.Context()
	job := client.Job.Create().SetTitle("t").SetCompany("c").SetURL("https://x/1").
		SetSource("s").SetScrapedAt(time.Now()).SaveX(ctx)
	uid, _ := login(t, client, "a")
	other, _ := login(t, client, "b")
	fill(t, client, uid, job.ID)
	fill(t, client, other, job.ID)
	client.DailyUsage.Create().SetDay("2026-12-31").SetKey("u:hash").SetCount(15).ExecX(ctx)
	before := client.User.GetX(ctx, other)

	attest.Ok(t, svc.DeleteUser(ctx, uid))
	attest.Ok(t, svc.DeleteUser(ctx, uid)) // as from two devices at once

	attest.Equal(t, client.User.Query().OnlyX(ctx).String(), before.String())
	sessions, applications, resumes := owners(t, client)
	attest.Equal(t, sessions, []int{other, other})
	attest.Equal(t, applications, []int{other})
	attest.Equal(t, resumes, []int{other})
	attest.Equal(t, client.Application.Query().OnlyX(ctx).Notes, "my notes")
	attest.Equal(t, client.Resume.Query().OnlyX(ctx).Text, "my resume")
	attest.Equal(t, client.Job.Query().CountX(ctx), 1)
	// Otherwise deleting an account would reset its daily limit.
	attest.Equal(t, client.DailyUsage.Query().OnlyX(ctx).Count, 15)

	again, err := svc.UpsertGoogleUser(ctx, "a", "a@x.com", "A")
	attest.Ok(t, err)
	attest.NotEqual(t, again.ID, uid)
	attest.Equal(t, again.QueryApplications().CountX(ctx)+again.QueryResume().CountX(ctx)+again.QuerySessions().CountX(ctx), 0)
}

func TestAuthService(t *testing.T) {
	t.Run("UpsertGoogleUser/Creates", func(t *testing.T) {
		svc, _ := authSetup(t)
		u, err := svc.UpsertGoogleUser(t.Context(), "sub-1", "a@x.com", "A")
		attest.Ok(t, err)
		attest.Equal(t, *u.GoogleSub, "sub-1")
		attest.Equal(t, u.Email, "a@x.com")
		attest.Equal(t, u.Name, "A")
	})
	t.Run("UpsertGoogleUser/SameSubUpdates", func(t *testing.T) {
		svc, client := authSetup(t)
		u1, err := svc.UpsertGoogleUser(t.Context(), "sub-1", "a@x.com", "A")
		attest.Ok(t, err)
		job := client.Job.Create().SetTitle("t").SetCompany("c").SetURL("https://x/1").
			SetSource("s").SetScrapedAt(time.Now()).SaveX(t.Context())
		client.Application.Create().SetUserID(u1.ID).SetJobID(job.ID).SaveX(t.Context())
		u2, err := svc.UpsertGoogleUser(t.Context(), "sub-1", "b@x.com", "B")
		attest.Ok(t, err)
		attest.Equal(t, u2.ID, u1.ID)
		attest.Equal(t, u2.Email, "b@x.com")
		attest.Equal(t, u2.Name, "B")
		attest.Equal(t, client.Application.Query().CountX(t.Context()), 1)
	})
	t.Run("UpsertGoogleUser/SameEmailDifferentSub", func(t *testing.T) {
		svc, _ := authSetup(t)
		u1, err := svc.UpsertGoogleUser(t.Context(), "sub-1", "a@x.com", "A")
		attest.Ok(t, err)
		u2, err := svc.UpsertGoogleUser(t.Context(), "sub-2", "a@x.com", "A")
		attest.Ok(t, err)
		attest.False(t, u1.ID == u2.ID)
	})
	t.Run("CreateSession/StoresOnlyHash", func(t *testing.T) {
		svc, client := authSetup(t)
		u := newUser(t, client, "a@x.com")
		token, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		raw, err := base64.RawURLEncoding.DecodeString(token)
		attest.Ok(t, err)
		attest.Equal(t, len(raw), 32)
		s := client.Session.Query().OnlyX(t.Context())
		sum := sha256.Sum256([]byte(token))
		attest.Equal(t, s.TokenHash, hex.EncodeToString(sum[:]))
		attest.False(t, s.TokenHash == token)
		attest.True(t, s.ExpiresAt.Sub(time.Now().Add(auth.SessionTTL)).Abs() < time.Minute)
	})
	t.Run("SessionUser/Valid", func(t *testing.T) {
		svc, client := authSetup(t)
		u := newUser(t, client, "a@x.com")
		token, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		id, ok, err := svc.SessionUser(t.Context(), token)
		attest.Ok(t, err)
		attest.True(t, ok)
		attest.Equal(t, id, u.ID)
	})
	t.Run("SessionUser/Unknown", func(t *testing.T) {
		svc, _ := authSetup(t)
		_, ok, err := svc.SessionUser(t.Context(), "nope")
		attest.Ok(t, err)
		attest.False(t, ok)
	})
	t.Run("SessionUser/ExpiredDeletesRow", func(t *testing.T) {
		svc, client := authSetup(t)
		u := newUser(t, client, "a@x.com")
		token, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		client.Session.Update().SetExpiresAt(time.Now().Add(-time.Hour)).ExecX(t.Context())
		_, ok, err := svc.SessionUser(t.Context(), token)
		attest.Ok(t, err)
		attest.False(t, ok)
		attest.Equal(t, client.Session.Query().CountX(t.Context()), 0)
	})
	t.Run("DeleteSession", func(t *testing.T) {
		svc, client := authSetup(t)
		u := newUser(t, client, "a@x.com")
		token, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		attest.Ok(t, svc.DeleteSession(t.Context(), token))
		_, ok, err := svc.SessionUser(t.Context(), token)
		attest.Ok(t, err)
		attest.False(t, ok)
		attest.Ok(t, svc.DeleteSession(t.Context(), token))
	})
	t.Run("DeleteExpiredSessions", func(t *testing.T) {
		svc, client := authSetup(t)
		u := newUser(t, client, "a@x.com")
		_, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		client.Session.Update().SetExpiresAt(time.Now().Add(-time.Second)).ExecX(t.Context())
		token, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)

		attest.Ok(t, svc.DeleteExpiredSessions(t.Context()))

		attest.Equal(t, client.Session.Query().CountX(t.Context()), 1)
		_, ok, err := svc.SessionUser(t.Context(), token)
		attest.Ok(t, err)
		attest.True(t, ok)
	})
	t.Run("DeleteUser", func(t *testing.T) {
		svc, client := authSetup(t)
		testDeleteUser(t, svc, client)
	})
}

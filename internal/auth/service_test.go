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
	t.Run("UserDeleteCascadesSessions", func(t *testing.T) {
		svc, client := authSetup(t)
		u := newUser(t, client, "a@x.com")
		_, err := svc.CreateSession(t.Context(), u.ID)
		attest.Ok(t, err)
		client.User.DeleteOneID(u.ID).ExecX(t.Context())
		attest.Equal(t, client.Session.Query().CountX(t.Context()), 0)
	})
}

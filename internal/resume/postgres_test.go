package resume_test

import (
	"testing"

	"github.com/anujpunekar20/carrier/internal/resume"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"go.akshayshah.org/attest"
)

// The upsert writes a vector(1024) through ON CONFLICT, which SQLite can't vouch for.
func TestResumePostgres(t *testing.T) {
	t.Run("SavesAndReplaces", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		svc := resume.NewService(client, (&fakeEmbed{}).embed)
		uid, _ := login(t, client, "a")
		other, _ := login(t, client, "b")
		save := func(userID int, text string) {
			_, err := svc.Save(t.Context(), userID, text)
			attest.Ok(t, err)
		}
		save(other, "other")
		save(uid, "first")
		untouched := stored(t, client, other)
		before := stored(t, client, uid)

		save(uid, "second")

		after := stored(t, client, uid) // OnlyX: one row for the user
		attest.Equal(t, after.ID, before.ID)
		attest.Equal(t, after.Text, "second")
		attest.Equal(t, len(after.Embedding.Slice()), 1024)
		attest.Equal(t, after.Embedding.Slice()[0], float32(3)) // third embed call
		attest.False(t, after.UpdatedAt.Before(before.UpdatedAt))

		same := stored(t, client, other)
		attest.Equal(t, same.Text, untouched.Text)
		attest.Equal(t, same.Embedding.Slice(), untouched.Embedding.Slice())
		attest.True(t, same.UpdatedAt.Equal(untouched.UpdatedAt))
	})
}

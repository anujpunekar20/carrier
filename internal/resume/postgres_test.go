package resume_test

import (
	"context"
	"testing"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/ent"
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

	// The save's final transaction must wait for a delete that already holds the
	// user's row, then see that it lost.
	t.Run("SaveWaitsForDelete", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		f := &fakeEmbed{}
		svc := resume.NewService(client, f.embed)
		uid, _ := login(t, client, "a")
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		_, err := svc.Save(ctx, uid, "old")
		attest.Ok(t, err)

		// Hold the delete inside its transaction, after it has bumped the user's row.
		locked, release := make(chan struct{}), make(chan struct{})
		client.Resume.Use(func(next ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
				if m.Op().Is(ent.OpDelete) {
					close(locked)
					select {
					case <-release:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				return next.Mutate(ctx, m)
			})
		})
		deleted := make(chan error, 1)
		f.during = func() {
			go func() { deleted <- svc.Delete(ctx, uid) }()
			select {
			case <-locked:
			case <-ctx.Done():
			}
		}
		// Let the delete finish only once the save is blocked on its lock.
		blocked := make(chan bool, 1)
		go func() {
			defer close(release)
			blocked <- waitForLock(ctx, client)
		}()

		_, err = svc.Save(ctx, uid, "slow")

		attest.ErrorIs(t, err, resume.ErrSuperseded) // 409, see TestSupersededSave
		attest.True(t, <-blocked)
		attest.Ok(t, <-deleted)
		attest.Equal(t, client.Resume.Query().CountX(t.Context()), 0)
	})
}

// waitForLock reports whether a query on the test's database started waiting for
// a lock before ctx ended.
func waitForLock(ctx context.Context, client *ent.Client) bool {
	for ctx.Err() == nil {
		waiting, err := client.User.Query().
			Where(func(s *entsql.Selector) {
				s.Where(entsql.ExprP(`EXISTS (
					SELECT 1 FROM pg_stat_activity
					WHERE datname = current_database() AND wait_event_type = 'Lock'
				)`))
			}).
			Exist(ctx)
		if err != nil {
			return false
		}
		if waiting {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

package resume_test

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/anujpunekar20/carrier/internal/auth"
	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/dailyusage"
	"github.com/anujpunekar20/carrier/internal/resume"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/anujpunekar20/carrier/internal/voyage"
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

	// Someone deletes the account while a save waits for its embedding.
	t.Run("AccountDeletedDuringSave", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		f := &fakeEmbed{}
		app := newApp(client, f.embed)
		uid, cookie := login(t, client, "a")
		other, otherCookie := login(t, client, "b")
		for _, c := range []string{cookie, otherCookie} {
			status, _ := put(t, app, c, "old")
			attest.Equal(t, status, http.StatusOK)
		}
		var inTransaction bool
		f.during = func() {
			inTransaction = activity(t.Context(), client, "state LIKE 'idle in transaction%'")
			attest.Ok(t, auth.NewService(client).DeleteUser(t.Context(), uid))
		}

		status, _ := put(t, app, cookie, "slow")

		attest.Equal(t, status, http.StatusConflict)
		attest.False(t, inTransaction) // the wait holds no locks
		attest.Equal(t, client.Resume.Query().OnlyX(t.Context()).UserID, other)
		attest.Equal(t, client.User.Query().OnlyX(t.Context()).ID, other)
		// The daily count outlives the account.
		day := time.Now().UTC().Format(time.DateOnly)
		attest.Equal(t, usage(t, client)[day+" "+account("a")], 2)
	})

	// Without a fixed order of locks, some of these would end in a deadlock.
	t.Run("AccountDeletedDuringSaves", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		svc := resume.NewService(client, func(context.Context, voyage.InputType, []string) ([][]float32, error) {
			return [][]float32{make([]float32, voyage.Dimensions)}, nil
		})
		for round := range 20 {
			uid, _ := login(t, client, strconv.Itoa(round))
			_, err := svc.Save(t.Context(), uid, "old")
			attest.Ok(t, err)
			errs := make(chan error, 8)
			for i := range cap(errs) {
				go func() {
					var err error
					if i%4 == 3 {
						time.Sleep(time.Duration(round) * 500 * time.Microsecond)
						err = auth.NewService(client).DeleteUser(t.Context(), uid)
					} else {
						_, err = svc.Save(t.Context(), uid, strconv.Itoa(i))
					}
					errs <- err
				}()
			}
			for range cap(errs) {
				err := <-errs
				attest.True(t, err == nil || errors.Is(err, resume.ErrSuperseded), attest.Sprint(err))
			}
			attest.Equal(t, client.Resume.Query().CountX(t.Context()), 0)
		}
	})

	// Twenty saves at once. Before the first one of a day there are no rows to lock.
	t.Run("LimitsHoldAtOnce", func(t *testing.T) {
		for name, tc := range map[string]struct {
			seeded map[string]int
			users  int
			calls  int64
			limit  error
		}{
			"OneLeftForUser":   {map[string]int{account("0"): 14, site: 14}, 1, 1, resume.ErrUserLimit},
			"OneLeftForSite":   {map[string]int{site: 199}, 20, 1, resume.ErrSiteLimit},
			"FirstSavesOfUser": {nil, 1, 15, resume.ErrUserLimit},
			"FirstSavesOfSite": {nil, 20, 20, nil},
		} {
			t.Run(name, func(t *testing.T) {
				client := testutil.NewPostgres(t)
				for key, count := range tc.seeded {
					seed(t, client, today, key, count)
				}
				var calls atomic.Int64
				svc := resume.NewService(client, func(context.Context, voyage.InputType, []string) ([][]float32, error) {
					calls.Add(1)
					return [][]float32{make([]float32, voyage.Dimensions)}, nil
				})
				svc.Now = func() time.Time { return lateToday }
				users := make([]int, tc.users)
				for i := range users {
					users[i], _ = login(t, client, strconv.Itoa(i))
				}

				errs := make(chan error, 20)
				for i := range cap(errs) {
					go func() {
						_, err := svc.Save(t.Context(), users[i%len(users)], strconv.Itoa(i))
						errs <- err
					}()
				}
				var refused int64
				for range cap(errs) {
					err := <-errs
					if tc.limit != nil && errors.Is(err, tc.limit) {
						refused++
						continue
					}
					// Saves by one user replace each other.
					attest.True(t, err == nil || errors.Is(err, resume.ErrSuperseded), attest.Sprint(err))
				}

				attest.Equal(t, calls.Load(), tc.calls)
				attest.Equal(t, refused, 20-tc.calls)
				attest.Equal(t, usage(t, client)[today+" "+site], tc.seeded[site]+int(tc.calls))
			})
		}
	})

	// A save that began before midnight has counted its user when the first save of
	// the new day removes the old rows. Each must wait for the other, not for a
	// deadlock.
	t.Run("CleanupDuringOldSave", func(t *testing.T) {
		client := testutil.NewPostgres(t)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		early, _ := login(t, client, "early")
		late, _ := login(t, client, "late")
		seed(t, client, today, site, 1) // before the user's row, so a scan locks it first
		seed(t, client, today, account("early"), 1)
		embed := func(context.Context, voyage.InputType, []string) ([][]float32, error) {
			return [][]float32{make([]float32, voyage.Dimensions)}, nil
		}
		oldDay, newDay := resume.NewService(client, embed), resume.NewService(client, embed)
		oldDay.Now = func() time.Time { return lateToday }
		newDay.Now = func() time.Time { return lateToday.Add(2 * time.Second) }
		logged := captureLog(t)

		saved, blocked := make(chan error, 1), false
		client.DailyUsage.Use(func(next ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
				day, _ := m.Field(dailyusage.FieldDay)
				key, _ := m.Field(dailyusage.FieldKey)
				if m.Op().Is(ent.OpCreate) && day == today && key == site {
					go func() {
						_, err := newDay.Save(ctx, late, "text")
						saved <- err
					}()
					blocked = waitForLock(ctx, client)
				}
				return next.Mutate(ctx, m)
			})
		})

		_, err := oldDay.Save(ctx, early, "text")

		attest.Ok(t, err)
		attest.True(t, blocked)
		attest.Ok(t, <-saved)
		attest.Equal(t, logged.String(), "")
	})
}

// waitForLock reports whether a query on the test's database started waiting for
// a lock before ctx ended.
func waitForLock(ctx context.Context, client *ent.Client) bool {
	for ctx.Err() == nil {
		if activity(ctx, client, "wait_event_type = 'Lock'") {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// activity reports whether a connection to the test's database matches where. It
// needs a user in the database.
func activity(ctx context.Context, client *ent.Client, where string) bool {
	found, err := client.User.Query().
		Where(func(s *entsql.Selector) {
			s.Where(entsql.ExprP(`EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE datname = current_database() AND ` + where + `
			)`))
		}).
		Exist(ctx)
	return err == nil && found
}

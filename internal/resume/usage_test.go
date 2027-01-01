package resume_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/dailyusage"
	"github.com/anujpunekar20/carrier/internal/resume"
	"github.com/anujpunekar20/carrier/internal/testutil"
	"github.com/lib/pq"
	"go.akshayshah.org/attest"
)

const (
	today = "2026-12-31"
	site  = "site"
)

// lateToday is 1.5 seconds before midnight UTC, in a zone where tomorrow has begun.
var lateToday = time.Date(2027, 1, 1, 5, 29, 58, 5e8, time.FixedZone("IST", 5.5*3600))

func account(sub string) string {
	sum := sha256.Sum256([]byte(sub))
	return "u:" + hex.EncodeToString(sum[:])
}

func seed(t *testing.T, client *ent.Client, day, key string, count int) {
	t.Helper()
	client.DailyUsage.Create().
		SetDay(day).
		SetKey(key).
		SetCount(count).
		ExecX(t.Context())
}

// usage returns every count by day and key.
func usage(t *testing.T, client *ent.Client) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for _, row := range client.DailyUsage.Query().AllX(t.Context()) {
		counts[row.Day+" "+row.Key] = row.Count
	}
	return counts
}

func TestDailyLimits(t *testing.T) {
	setup := func(t *testing.T) (*resume.Service, *ent.Client, *fakeEmbed) {
		t.Helper()
		client := testutil.NewClient(t)
		f := &fakeEmbed{}
		svc := resume.NewService(client, f.embed)
		svc.Now = func() time.Time { return lateToday }
		return svc, client, f
	}
	// refused saves over HTTP and expects a 429 with this message.
	refused := func(t *testing.T, client *ent.Client, svc *resume.Service, cookie, message string) {
		t.Helper()
		resp := testutil.DoAs(t, serve(client, svc), cookie, http.MethodPut, path, map[string]string{"text": "refused"})
		defer resp.Body.Close() //nolint:errcheck
		var out body
		testutil.Decode(t, resp, &out)
		attest.Equal(t, resp.StatusCode, http.StatusTooManyRequests)
		attest.Equal(t, out.Error, message)
		attest.Equal(t, resp.Header.Get("Retry-After"), "2") // rounded up
	}

	t.Run("User", func(t *testing.T) {
		svc, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		seed(t, client, today, account("a"), 14)
		seed(t, client, today, site, 50)

		_, err := svc.Save(t.Context(), uid, "15th")
		attest.Ok(t, err)
		_, err = svc.Save(t.Context(), uid, "16th")
		attest.ErrorIs(t, err, resume.ErrUserLimit)
		refused(t, client, svc, cookie, "You've reached today's limit for saving resumes. Please try again tomorrow.")

		attest.Equal(t, f.calls, 1)
		attest.Equal(t, stored(t, client, uid).Text, "15th")
		attest.Equal(t, usage(t, client), map[string]int{
			today + " " + account("a"): 15,
			today + " " + site:         51,
		})
	})

	t.Run("Site", func(t *testing.T) {
		svc, client, f := setup(t)
		uid, cookie := login(t, client, "a")
		seed(t, client, today, site, 199)

		_, err := svc.Save(t.Context(), uid, "200th")
		attest.Ok(t, err)
		_, err = svc.Save(t.Context(), uid, "201st")
		attest.ErrorIs(t, err, resume.ErrSiteLimit)
		refused(t, client, svc, cookie, "Resume matching has reached today's limit. Please try again tomorrow.")

		attest.Equal(t, f.calls, 1)
		attest.Equal(t, stored(t, client, uid).Text, "200th")
		attest.Equal(t, usage(t, client), map[string]int{
			today + " " + account("a"): 1,
			today + " " + site:         200,
		})
	})

	t.Run("UnchangedTextIsFree", func(t *testing.T) {
		svc, client, _ := setup(t)
		uid, _ := login(t, client, "a")
		seed(t, client, today, account("a"), 14)

		for range 3 {
			_, err := svc.Save(t.Context(), uid, "same")
			attest.Ok(t, err)
		}

		attest.Equal(t, usage(t, client)[today+" "+account("a")], 15)
	})

	t.Run("FailedCallCounts", func(t *testing.T) {
		svc, client, f := setup(t)
		uid, _ := login(t, client, "a")
		f.err = errors.New("voyage: unexpected status 500")

		_, err := svc.Save(t.Context(), uid, "text")

		attest.ErrorIs(t, err, resume.ErrEmbedding)
		attest.Equal(t, usage(t, client), map[string]int{
			today + " " + account("a"): 1,
			today + " " + site:         1,
		})
	})

	t.Run("NewDay", func(t *testing.T) {
		svc, client, _ := setup(t)
		uid, _ := login(t, client, "a")
		seed(t, client, "2026-12-30", account("b"), 3)
		seed(t, client, today, account("a"), 15)
		seed(t, client, today, site, 200)
		svc.Now = func() time.Time { return lateToday.Add(2 * time.Second) }

		_, err := svc.Save(t.Context(), uid, "text")

		attest.Ok(t, err)
		attest.Equal(t, usage(t, client), map[string]int{
			"2027-01-01 " + account("a"): 1,
			"2027-01-01 " + site:         1,
		})
	})

	t.Run("NewAccountSameGoogleUser", func(t *testing.T) {
		svc, client, f := setup(t)
		uid, _ := login(t, client, "a")
		seed(t, client, today, account("a"), 14)
		_, err := svc.Save(t.Context(), uid, "text")
		attest.Ok(t, err)
		client.User.DeleteOneID(uid).ExecX(t.Context())
		again, _ := login(t, client, "a")
		attest.NotEqual(t, again, uid)

		_, err = svc.Save(t.Context(), again, "text")

		attest.ErrorIs(t, err, resume.ErrUserLimit)
		attest.Equal(t, f.calls, 1)
	})

	t.Run("WithoutGoogleID", func(t *testing.T) {
		svc, client, _ := setup(t)
		create := func() int {
			return client.User.Create().
				SetEmail("same@x.com").
				SaveX(t.Context()).ID
		}
		a, b := create(), create()
		c, _ := login(t, client, strconv.Itoa(a)) // a Google ID equal to a's user ID
		for i := range 15 {
			_, err := svc.Save(t.Context(), a, strconv.Itoa(i))
			attest.Ok(t, err)
		}

		_, err := svc.Save(t.Context(), a, "16th")
		attest.ErrorIs(t, err, resume.ErrUserLimit)
		for _, other := range []int{b, c} {
			_, err = svc.Save(t.Context(), other, "text")
			attest.Ok(t, err)
		}
	})

	t.Run("WithoutKey", func(t *testing.T) {
		client := testutil.NewClient(t)
		svc := resume.NewService(client, nil)
		svc.Now = func() time.Time { return lateToday }
		_, cookie := login(t, client, "a")
		seed(t, client, today, account("a"), 15)

		status, out := put(t, serve(client, svc), cookie, "text")

		attest.Equal(t, status, http.StatusServiceUnavailable)
		attest.Equal(t, out.Error, "resume matching is not configured")
	})

	// Each case makes one kind of statement on the counts fail.
	t.Run("DatabaseFailure", func(t *testing.T) {
		for name, tc := range map[string]struct {
			op     ent.Op
			status int
			calls  int
			logged string
		}{
			"Count":   {ent.OpCreate, http.StatusInternalServerError, 0, "save resume: SQLSTATE 40001"},
			"Cleanup": {ent.OpDelete, http.StatusOK, 1, "delete old usage counts: SQLSTATE 40001"},
		} {
			t.Run(name, func(t *testing.T) {
				svc, client, f := setup(t)
				_, cookie := login(t, client, "a")
				client.DailyUsage.Use(func(next ent.Mutator) ent.Mutator {
					return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
						if key, _ := m.Field(dailyusage.FieldKey); m.Op().Is(tc.op) && (tc.op != ent.OpCreate || key == site) {
							return nil, &pq.Error{Code: "40001", Message: "quotes " + account("a")}
						}
						return next.Mutate(ctx, m)
					})
				})
				logged := captureLog(t)

				status, _ := put(t, serve(client, svc), cookie, "private text")

				attest.Equal(t, status, tc.status)
				attest.Equal(t, f.calls, tc.calls)
				attest.True(t, strings.Contains(logged.String(), tc.logged), attest.Sprint(logged.String()))
				attest.False(t, strings.Contains(logged.String(), "private"))
				attest.False(t, strings.Contains(logged.String(), account("a")))
				if tc.op == ent.OpCreate {
					attest.Equal(t, len(usage(t, client)), 0) // the user's count is undone too
				}
			})
		}
	})
}

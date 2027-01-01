package resume

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/dailyusage"
	"github.com/anujpunekar20/carrier/internal/ent/predicate"
	"github.com/anujpunekar20/carrier/internal/middleware"
)

// Saves that reach Voyage, per UTC day. A call that fails counts too.
const (
	userLimit = 15
	siteLimit = 200
)

const siteKey = "site"

var (
	ErrUserLimit = errors.New("resume: user's daily limit reached")
	ErrSiteLimit = errors.New("resume: site's daily limit reached")
)

// limitError wraps ErrUserLimit or ErrSiteLimit with the seconds until the next day.
type limitError struct {
	error
	retryAfter int
}

func (e limitError) Unwrap() error { return e.error }

// accountKey stays the same when someone deletes their account and signs in again.
func accountKey(u *ent.User) string {
	if u.GoogleSub == nil {
		return fmt.Sprintf("id:%d", u.ID)
	}
	sum := sha256.Sum256([]byte(*u.GoogleSub))
	return "u:" + hex.EncodeToString(sum[:])
}

// reserve counts one save for the user and the site, or neither if one of them
// has reached its limit.
func (s *Service) reserve(ctx context.Context, u *ent.User) error {
	now := s.Now().UTC()
	day := now.Format(time.DateOnly)

	tx, err := s.db.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	// Always the user first, so that two saves can't deadlock.
	for _, c := range []struct {
		key   string
		limit int
		err   error
	}{
		{accountKey(u), userLimit, ErrUserLimit},
		{siteKey, siteLimit, ErrSiteLimit},
	} {
		// Add, then check: the row stays locked until the transaction ends.
		if err := tx.DailyUsage.Create().
			SetDay(day).
			SetKey(c.key).
			SetCount(1).
			OnConflictColumns(dailyusage.FieldDay, dailyusage.FieldKey).
			AddCount(1).
			Exec(ctx); err != nil {
			return err
		}
		row, err := tx.DailyUsage.Query().
			Where(dailyusage.Day(day), dailyusage.Key(c.key)).
			Only(ctx)
		if err != nil {
			return err
		}
		if row.Count > c.limit {
			midnight := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
			return limitError{c.err, int((midnight.Sub(now) + time.Second - 1) / time.Second)}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	// Two statements, users first: one could lock the old site row, then wait for a
	// save from just before midnight that holds its user's row and needs the site's.
	for _, keys := range []predicate.DailyUsage{dailyusage.KeyNEQ(siteKey), dailyusage.Key(siteKey)} {
		if _, err := s.db.DailyUsage.Delete().
			Where(dailyusage.DayLT(day), keys).
			Exec(ctx); err != nil {
			middleware.LogError(ctx, "delete old usage counts", err)
		}
	}
	return nil
}

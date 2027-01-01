// Package resume stores a user's approved resume text and its embedding. The
// text is personal data: never log it, the vector, or request bodies.
package resume

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anujpunekar20/carrier/internal/ent"
	entresume "github.com/anujpunekar20/carrier/internal/ent/resume"
	"github.com/anujpunekar20/carrier/internal/ent/user"
	"github.com/anujpunekar20/carrier/internal/voyage"
	"github.com/pgvector/pgvector-go"
)

// MaxChars is the longest resume accepted, in runes after trimming.
const MaxChars = 20000

const embedTimeout = 20 * time.Second

// InputError is a rejected resume text; its message is safe to show the user.
type InputError string

func (e InputError) Error() string { return string(e) }

// ErrEmbedding marks a failed or timed out embedding call, as opposed to a
// database failure.
var ErrEmbedding = errors.New("resume: embedding failed")

// ErrSuperseded marks a save that lost to a delete, of the resume or the account,
// or to another save made while it was waiting for its embedding.
var ErrSuperseded = errors.New("resume: superseded by a later change")

type Service struct {
	Now func() time.Time // the daily limits' clock

	db    *ent.Client
	embed voyage.EmbedFunc // nil without a Voyage key
}

func NewService(db *ent.Client, embed voyage.EmbedFunc) *Service {
	return &Service{
		Now:   time.Now,
		db:    db,
		embed: embed,
	}
}

// Get returns the user's resume; ent.IsNotFound if there is none.
func (s *Service) Get(ctx context.Context, userID int) (*ent.Resume, error) {
	return s.db.Resume.Query().
		Where(entresume.UserID(userID)).
		Only(ctx)
}

// Save trims outer whitespace, embeds the text and stores both. Unchanged text
// is returned as is, without an embedding call. The resume is only written once
// the embedding succeeds, so a failure keeps the previous one.
//
// Each embedding call counts towards the daily limits: ErrUserLimit, ErrSiteLimit.
//
// Every save and delete first bumps the user's resume_rev. A save whose rev is no
// longer current when its embedding arrives writes nothing: ErrSuperseded.
func (s *Service) Save(ctx context.Context, userID int, text string) (*ent.Resume, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return nil, InputError("resume text is required")
	case utf8.RuneCountInString(text) > MaxChars:
		return nil, InputError(fmt.Sprintf("resume must be at most %d characters", MaxChars))
	}

	// Before the unchanged check: saving the current text again also cancels a
	// slower save of other text.
	u, err := s.db.User.UpdateOneID(userID).
		AddResumeRev(1).
		Save(ctx)
	if ent.IsNotFound(err) { // the account was deleted meanwhile
		return nil, ErrSuperseded
	}
	if err != nil {
		return nil, err
	}

	old, err := s.Get(ctx, userID)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if err == nil && old.Text == text {
		return old, nil
	}

	if s.embed == nil {
		return nil, voyage.ErrNotConfigured
	}
	if err := s.reserve(ctx, u); err != nil {
		return nil, err
	}
	vector, err := s.embedQuery(ctx, text)
	if err != nil {
		return nil, err
	}

	return s.store(ctx, userID, u.ResumeRev, text, vector)
}

// store writes the resume if rev is still the user's current one. It honours ctx:
// nothing is written once ctx is cancelled.
func (s *Service) store(
	ctx context.Context,
	userID int,
	rev int,
	text string,
	vector pgvector.Vector,
) (*ent.Resume, error) {
	tx, err := s.db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	// An update, not a read: it locks the user's row, so a concurrent save or
	// delete either finished before this check or waits for the commit.
	current, err := tx.User.Update().
		Where(user.ID(userID), user.ResumeRev(rev)).
		SetResumeRev(rev).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	if current == 0 {
		return nil, ErrSuperseded
	}

	if err := tx.Resume.Create().
		SetUserID(userID).
		SetText(text).
		SetEmbedding(vector).
		OnConflictColumns(entresume.FieldUserID).
		UpdateText().
		UpdateEmbedding().
		UpdateUpdatedAt().
		Exec(ctx); err != nil {
		return nil, err
	}
	saved, err := tx.Resume.Query().
		Where(entresume.UserID(userID)).
		Only(ctx)
	if err != nil {
		return nil, err
	}
	return saved, tx.Commit()
}

func (s *Service) embedQuery(ctx context.Context, text string) (pgvector.Vector, error) {
	ctx, cancel := context.WithTimeout(ctx, embedTimeout)
	defer cancel()

	vectors, err := s.embed(ctx, voyage.Query, []string{text})
	if err != nil {
		return pgvector.Vector{}, fmt.Errorf("%w: %w", ErrEmbedding, err)
	}
	return pgvector.NewVector(vectors[0]), nil
}

// Delete removes the user's resume and cancels any pending save;
// ent.IsNotFound if there was no resume.
func (s *Service) Delete(ctx context.Context, userID int) error {
	tx, err := s.db.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	// The user's row goes first, as in store, so that the two can't deadlock.
	if err := tx.User.Update().
		Where(user.ID(userID)).
		AddResumeRev(1).
		Exec(ctx); err != nil {
		return err
	}
	deleted, err := tx.Resume.Delete().
		Where(entresume.UserID(userID)).
		Exec(ctx)
	if err != nil {
		return err
	}
	// Commit even if nothing was deleted: the bump cancels a pending first save.
	if err := tx.Commit(); err != nil {
		return err
	}
	if deleted == 0 {
		return &ent.NotFoundError{}
	}
	return nil
}

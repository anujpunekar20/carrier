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

type Service struct {
	db    *ent.Client
	embed voyage.EmbedFunc
}

func NewService(db *ent.Client, embed voyage.EmbedFunc) *Service {
	return &Service{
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
// is returned as is, without an embedding call. Nothing is written unless the
// embedding succeeds, so a failure keeps the previous resume.
func (s *Service) Save(ctx context.Context, userID int, text string) (*ent.Resume, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return nil, InputError("resume text is required")
	case utf8.RuneCountInString(text) > MaxChars:
		return nil, InputError(fmt.Sprintf("resume must be at most %d characters", MaxChars))
	case strings.ContainsRune(text, 0): // Postgres text cannot hold NUL
		return nil, InputError("resume contains unsupported characters")
	}

	old, err := s.Get(ctx, userID)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if err == nil && old.Text == text {
		return old, nil
	}

	vector, err := s.embedQuery(ctx, text)
	if err != nil {
		return nil, err
	}

	// Exec honours ctx: nothing is written once ctx is cancelled.
	if err := s.db.Resume.Create().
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
	return s.Get(ctx, userID)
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

// Delete removes the user's resume; ent.IsNotFound if there is none.
func (s *Service) Delete(ctx context.Context, userID int) error {
	id, err := s.db.Resume.Query().
		Where(entresume.UserID(userID)).
		OnlyID(ctx)
	if err != nil {
		return err
	}
	return s.db.Resume.DeleteOneID(id).Exec(ctx)
}

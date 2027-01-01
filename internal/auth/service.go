package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/session"
	"github.com/anujpunekar20/carrier/internal/ent/user"
)

const SessionCookie = "session"
const SessionTTL = 30 * 24 * time.Hour

type Service struct{ db *ent.Client }

func NewService(db *ent.Client) *Service { return &Service{db} }

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// UpsertGoogleUser finds or creates the user for a Google subject, refreshing email and name.
func (s *Service) UpsertGoogleUser(ctx context.Context, sub, email, name string) (*ent.User, error) {
	id, err := s.db.User.Create().
		SetGoogleSub(sub).
		SetEmail(email).
		SetName(name).
		OnConflictColumns(user.FieldGoogleSub).
		UpdateEmail().
		UpdateName().
		ID(ctx)
	if err != nil {
		return nil, err
	}
	return s.db.User.Get(ctx, id)
}

// CreateSession returns a new random token; only its hash is stored.
func (s *Service) CreateSession(ctx context.Context, userID int) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	token := base64.RawURLEncoding.EncodeToString(b)
	if err := s.db.Session.Create().
		SetTokenHash(hashToken(token)).
		SetExpiresAt(time.Now().Add(SessionTTL)).
		SetUserID(userID).
		Exec(ctx); err != nil {
		return "", err
	}
	return token, nil
}

// SessionUser resolves a token to a user id; expired sessions are deleted.
func (s *Service) SessionUser(ctx context.Context, token string) (int, bool, error) {
	sess, err := s.db.Session.Query().
		Where(session.TokenHash(hashToken(token))).
		Only(ctx)
	if ent.IsNotFound(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}

	if sess.ExpiresAt.Before(time.Now()) {
		_, err = s.db.Session.Delete().
			Where(session.ID(sess.ID)).
			Exec(ctx)
		return 0, false, err
	}
	return sess.UserID, true, nil
}

// DeleteSession removes the session; a missing one is not an error.
func (s *Service) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.Session.Delete().
		Where(session.TokenHash(hashToken(token))).
		Exec(ctx)
	return err
}

// DeleteExpiredSessions removes those nobody came back with; SessionUser only
// removes the one it is asked about.
func (s *Service) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.db.Session.Delete().
		Where(session.ExpiresAtLT(time.Now())).
		Exec(ctx)
	return err
}

func (s *Service) GetUser(ctx context.Context, id int) (*ent.User, error) {
	return s.db.User.Get(ctx, id)
}

// DeleteUser removes the user; the database then removes their sessions, resume
// and applications. A missing user is not an error: two devices may ask at once.
func (s *Service) DeleteUser(ctx context.Context, id int) error {
	_, err := s.db.User.Delete().
		Where(user.ID(id)).
		Exec(ctx)
	return err
}

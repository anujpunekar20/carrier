package services

import (
	"context"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/user"
)

type UserService struct {
	db *ent.Client
}

func NewUserService(db *ent.Client) *UserService {
	return &UserService{db}
}

// EnsureUser finds the user with this email or creates it. Idempotent.
func (s *UserService) EnsureUser(ctx context.Context, email string) (*ent.User, error) {
	id, err := s.db.User.Create().SetEmail(email).
		OnConflictColumns(user.FieldEmail).UpdateNewValues().ID(ctx)
	if err != nil {
		return nil, err
	}
	return s.db.User.Get(ctx, id)
}

package jobs

import (
	"context"

	"github.com/anujpunekar20/carrier/internal/ent"
	"github.com/anujpunekar20/carrier/internal/ent/application"
)

// ApplicationInput is a partial update: nil fields are left unchanged.
type ApplicationInput struct {
	Status *application.Status `json:"status"`
	Notes  *string             `json:"notes"`
}

// UpsertApplication creates or updates the user's application for a job.
// The create builder carries the values, so ent's create-time validators
// (notes length, status enum) run on both the insert and the conflict path.
// A constraint error means that the user no longer exists.
func (s *Service) UpsertApplication(
	ctx context.Context,
	userID, jobID int,
	in ApplicationInput,
) (*ent.Application, error) {
	if _, err := s.db.Job.Get(ctx, jobID); err != nil {
		return nil, err
	}

	c := s.db.Application.Create().
		SetUserID(userID).
		SetJobID(jobID)
	if in.Status != nil {
		c = c.SetStatus(*in.Status)
	}
	if in.Notes != nil {
		c = c.SetNotes(*in.Notes)
	}

	id, err := c.
		OnConflictColumns(application.FieldUserID, application.FieldJobID).
		Update(func(u *ent.ApplicationUpsert) {
			if in.Status != nil {
				u.UpdateStatus()
			}
			if in.Notes != nil {
				u.UpdateNotes()
			}
			u.UpdateUpdatedAt()
		}).
		ID(ctx)
	if ent.IsConstraintError(err) {
		// The job or the user was deleted since. If it was the job, say so.
		if _, err := s.db.Job.Get(ctx, jobID); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}

	return s.db.Application.Get(ctx, id)
}

// DeleteApplication removes the user's application; ent.IsNotFound if absent.
func (s *Service) DeleteApplication(ctx context.Context, userID, jobID int) error {
	id, err := s.db.Application.Query().
		Where(application.UserID(userID), application.JobID(jobID)).
		OnlyID(ctx)
	if err != nil {
		return err
	}

	return s.db.Application.DeleteOneID(id).Exec(ctx)
}

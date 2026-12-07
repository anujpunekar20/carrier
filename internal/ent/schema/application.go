package schema

import (
	"errors"
	"time"
	"unicode/utf8"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Application is one user's tracking state (status, notes) for one job.
type Application struct {
	ent.Schema
}

func (Application) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("status").
			Values("saved", "applied", "interview", "offer", "rejected").
			Default("saved"),
		field.Text("notes").Optional().Validate(func(s string) error {
			if utf8.RuneCountInString(s) > 5000 { // characters, not bytes (MaxLen counts bytes)
				return errors.New("notes too long (max 5000 characters)")
			}
			return nil
		}),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
		field.Int("user_id"),
		field.Int("job_id"),
	}
}

func (Application) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("applications").Field("user_id").Unique().Required(),
		edge.From("job", Job.Type).Ref("applications").Field("job_id").Unique().Required(),
	}
}

func (Application) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id", "job_id").Unique()}
}

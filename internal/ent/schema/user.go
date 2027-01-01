package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// User holds the schema definition for the User entity.
type User struct {
	ent.Schema
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("email"),
		field.String("google_sub").Optional().Nillable().Unique(),
		field.String("name").Optional(),
		field.Time("created_at").Default(time.Now).Immutable(),
		// Bumped by every resume save and delete, so a slow save can tell it is stale.
		field.Int("resume_rev").Default(0).StructTag(`json:"-"`),
	}
}

func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("applications", Application.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("sessions", Session.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("resume", Resume.Type).
			Unique().
			Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"github.com/pgvector/pgvector-go"
)

// Resume is one user's resume text and its embedding.
type Resume struct {
	ent.Schema
}

func (Resume) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id").Unique(),
		field.Text("text").Sensitive(),
		field.Other("embedding", pgvector.Vector{}).
			SchemaType(map[string]string{
				dialect.Postgres: "vector(1024)",
				dialect.SQLite:   "text",
			}).
			Sensitive(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Resume) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("resume").Field("user_id").Unique().Required(),
	}
}

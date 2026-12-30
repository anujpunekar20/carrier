package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"github.com/pgvector/pgvector-go"
)

// JobEmbedding is the embedding of one job's content.
type JobEmbedding struct {
	ent.Schema
}

func (JobEmbedding) Fields() []ent.Field {
	return []ent.Field{
		field.Int("job_id").Unique(),
		field.String("content_hash"),
		field.Other("embedding", pgvector.Vector{}).
			SchemaType(map[string]string{
				dialect.Postgres: "vector(1024)",
				dialect.SQLite:   "text",
			}).
			Sensitive(),
	}
}

func (JobEmbedding) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("job", Job.Type).Ref("embedding").Field("job_id").Unique().Required(),
	}
}

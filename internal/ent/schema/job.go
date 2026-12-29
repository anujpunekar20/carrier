package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Job holds the schema definition for the Job entity.
type Job struct {
	ent.Schema
}

// Fields of the Job.
func (Job) Fields() []ent.Field {
	return []ent.Field{
		field.String("title"),
		field.String("company"),
		field.String("location").Optional(),
		field.String("salary").Optional(),
		field.String("employment_type").Optional(),
		field.String("url").Unique(),
		field.String("source"),
		field.Text("description").Optional(),      // plain text: search + matching
		field.Text("description_html").Optional(), // sanitized HTML: display only
		field.Time("posted_on").Optional().Nillable(),
		field.Time("scraped_at"),
		field.String("region").Optional(), // "india", "remote" (unrestricted) or "": see scraper.Region
		field.Bool("senior").Default(false),
	}
}

func (Job) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("applications", Application.Type).
			Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("embedding", JobEmbedding.Type).
			Unique().
			Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

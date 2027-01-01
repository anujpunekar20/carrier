package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// DailyUsage counts one day's embedding calls for one account or for the whole
// site. It has no edge to User, so deleting the account doesn't reset the count.
type DailyUsage struct {
	ent.Schema
}

func (DailyUsage) Fields() []ent.Field {
	return []ent.Field{
		field.String("day"), // 2006-01-02, UTC
		field.String("key"),
		field.Int("count"),
	}
}

func (DailyUsage) Indexes() []ent.Index {
	return []ent.Index{index.Fields("day", "key").Unique()}
}

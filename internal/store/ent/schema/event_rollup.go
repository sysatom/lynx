package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// EventRollup is an hourly aggregate for analytics.
type EventRollup struct {
	ent.Schema
}

// Fields of EventRollup.
func (EventRollup) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").Positive().Immutable(),
		field.Time("bucket"),
		field.String("type").NotEmpty(),
		field.String("source").NotEmpty(),
		field.String("severity").NotEmpty(),
		field.Int64("count").Default(0),
	}
}

// Indexes of EventRollup.
func (EventRollup) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("bucket", "type", "source", "severity").Unique(),
		index.Fields("bucket"),
	}
}

// Annotations of EventRollup.
func (EventRollup) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "event_rollups"}}
}

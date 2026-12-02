package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Event is the 1:1 UI projection of a RawEvent.
type Event struct {
	ent.Schema
}

// Fields of Event.
func (Event) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("raw_event_id").NotEmpty().Unique(),
		field.String("type").NotEmpty(),
		field.String("source").NotEmpty(),
		field.String("title").NotEmpty(),
		field.String("severity").NotEmpty(),
		field.String("status").NotEmpty(),
		field.Time("occurred_at"),
		field.Time("created_at").Default(time.Now),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes of Event.
func (Event) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("occurred_at"),
		index.Fields("type", "occurred_at"),
		index.Fields("status", "occurred_at"),
	}
}

// Annotations of Event.
func (Event) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "events"}}
}

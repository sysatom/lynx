package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// RawEvent is an immutable ingested fact.
type RawEvent struct {
	ent.Schema
}

// Fields of RawEvent.
func (RawEvent) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("source").NotEmpty(),
		field.String("external_id").NotEmpty(),
		field.String("type").NotEmpty(),
		field.JSON("payload", map[string]any{}).Default(map[string]any{}),
		field.String("title").Default(""),
		field.String("icon").Default(""),
		field.Time("occurred_at"),
		field.Time("received_at").Default(time.Now),
	}
}

// Indexes of RawEvent.
func (RawEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("source", "external_id").Unique(),
		index.Fields("occurred_at"),
		index.Fields("type", "occurred_at"),
	}
}

// Annotations of RawEvent.
func (RawEvent) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "raw_events"}}
}

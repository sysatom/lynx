package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PipelineCooldown stores the last successful trigger claim for one
// pipeline, RawEvent type, and source. Used to debounce flapping triggers.
type PipelineCooldown struct {
	ent.Schema
}

// Fields of PipelineCooldown.
func (PipelineCooldown) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("pipeline_id").NotEmpty(),
		field.String("event_type").Default(""),
		field.String("source").Default(""),
		field.Time("last_triggered_at"),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Indexes of PipelineCooldown.
func (PipelineCooldown) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("pipeline_id", "event_type", "source").Unique(),
	}
}

// Annotations of PipelineCooldown.
func (PipelineCooldown) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "pipeline_cooldowns"}}
}

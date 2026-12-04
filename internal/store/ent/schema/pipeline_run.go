package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PipelineRun records one pipeline execution.
type PipelineRun struct {
	ent.Schema
}

// Fields of PipelineRun.
func (PipelineRun) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("pipeline_id").NotEmpty(),
		field.String("raw_event_id").NotEmpty(),
		field.String("status").NotEmpty(),
		field.String("error").Default(""),
		field.Time("created_at").Default(time.Now),
		field.Time("finished_at").Optional().Nillable(),
	}
}

// Indexes of PipelineRun.
func (PipelineRun) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("pipeline_id", "created_at", "id"),
		index.Fields("status", "created_at", "id"),
		index.Fields("created_at", "id"),
		index.Fields("raw_event_id"),
	}
}

// Annotations of PipelineRun.
func (PipelineRun) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "pipeline_runs"}}
}

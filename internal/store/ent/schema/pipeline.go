package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// Pipeline stores a pipeline definition document.
type Pipeline struct {
	ent.Schema
}

// Fields of Pipeline.
func (Pipeline) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("name").NotEmpty().Unique(),
		field.Bool("enabled").Default(true),
		field.JSON("definition", map[string]any{}).Default(map[string]any{}),
		field.Time("created_at").Default(time.Now),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Annotations of Pipeline.
func (Pipeline) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "pipelines"}}
}

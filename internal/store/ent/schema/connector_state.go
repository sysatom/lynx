package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// ConnectorState persists one connector's polling cursor and health.
type ConnectorState struct {
	ent.Schema
}

// Fields of ConnectorState.
func (ConnectorState) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(), // connector name
		field.Bytes("cursor").Optional(),
		field.Time("last_poll_at").Optional().Nillable(),
		field.Time("last_success_at").Optional().Nillable(),
		field.String("last_error").Default(""),
		field.Int("consecutive_failures").Default(0),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Annotations of ConnectorState.
func (ConnectorState) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "connector_states"}}
}

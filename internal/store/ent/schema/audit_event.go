package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AuditEvent is one recorded security-sensitive action.
type AuditEvent struct {
	ent.Schema
}

// Fields of AuditEvent.
func (AuditEvent) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.Time("at").Default(time.Now),
		field.String("actor_id").Default(""),
		field.String("action").NotEmpty(),
		field.String("target_type").Default(""),
		field.String("target_id").Default(""),
		field.String("target_name").Default(""),
		field.String("result").NotEmpty(),
		field.String("ip").Default(""),
		field.String("user_agent").Default(""),
		field.JSON("context", map[string]any{}).Default(map[string]any{}),
	}
}

// Indexes of AuditEvent.
func (AuditEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("at"),
		index.Fields("action", "at"),
		index.Fields("result", "at"),
	}
}

// Annotations of AuditEvent.
func (AuditEvent) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "audit_events"}}
}

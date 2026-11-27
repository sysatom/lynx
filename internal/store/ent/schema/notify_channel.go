package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// NotifyChannel is an outbound notification destination.
type NotifyChannel struct {
	ent.Schema
}

// Fields of NotifyChannel.
func (NotifyChannel) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("name").NotEmpty().Unique(),
		field.String("kind").NotEmpty(),
		field.JSON("config", map[string]any{}).Default(map[string]any{}),
		field.Bool("enabled").Default(true),
	}
}

// Annotations of NotifyChannel.
func (NotifyChannel) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "notify_channels"}}
}

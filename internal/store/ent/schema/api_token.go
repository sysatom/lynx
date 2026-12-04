package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// APIToken is an API credential (hash only). Scope is ingest or read.
type APIToken struct {
	ent.Schema
}

// Fields of APIToken.
func (APIToken) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("name").NotEmpty(),
		field.String("note").Default(""),
		field.String("scope").NotEmpty().Default("ingest"),
		field.JSON("allowed_sources", []string{}).Default([]string{}),
		field.String("token_hash").NotEmpty().Unique(),
		field.Time("created_at").Immutable().Default(time.Now),
		field.Time("last_used_at").Optional().Nillable(),
	}
}

// Annotations of APIToken.
func (APIToken) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "api_tokens"}}
}

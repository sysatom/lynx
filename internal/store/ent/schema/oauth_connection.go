package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// OAuthConnection stores sealed cloud tokens.
type OAuthConnection struct {
	ent.Schema
}

// Fields of OAuthConnection.
func (OAuthConnection) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("provider").NotEmpty().Unique(),
		field.String("access_token_enc").NotEmpty(),
		field.String("refresh_token_enc").Default(""),
		field.JSON("meta", map[string]any{}).Default(map[string]any{}),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Annotations of OAuthConnection.
func (OAuthConnection) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "oauth_connections"}}
}

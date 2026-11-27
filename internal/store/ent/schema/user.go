package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// User is the single-instance owner account.
type User struct {
	ent.Schema
}

// Fields of User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("password_hash").NotEmpty(),
		field.String("totp_secret_enc").Default(""),
		field.Bool("totp_enabled").Default(false),
		field.Strings("recovery_hashes").Default([]string{}),
		field.Time("created_at").Immutable().Default(time.Now),
	}
}

// Annotations of User.
func (User) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "users"}}
}

package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// IngestIdempotency stores a recent ingest Idempotency-Key and its
// write results so a retried request can be replayed without a second
// RawEvent write. Rows expire; source+external_id remains the durable
// uniqueness rule.
type IngestIdempotency struct {
	ent.Schema
}

// Fields of IngestIdempotency.
func (IngestIdempotency) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("principal").NotEmpty(),
		field.String("key_hash").NotEmpty(),
		field.JSON("results", []map[string]any{}).Default([]map[string]any{}),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("expires_at"),
	}
}

// Indexes of IngestIdempotency.
func (IngestIdempotency) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("principal", "key_hash").Unique(),
		index.Fields("expires_at"),
	}
}

// Annotations of IngestIdempotency.
func (IngestIdempotency) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "ingest_idempotency"}}
}

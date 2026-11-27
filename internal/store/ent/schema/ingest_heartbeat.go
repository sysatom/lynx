package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// IngestHeartbeat tracks last write per source (id == source).
type IngestHeartbeat struct {
	ent.Schema
}

// Fields of IngestHeartbeat.
func (IngestHeartbeat) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(), // source name
		field.Time("last_seen_at").Default(time.Now),
		field.String("last_external_id").Default(""),
	}
}

// Annotations of IngestHeartbeat.
func (IngestHeartbeat) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "ingest_heartbeats"}}
}

package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// NotifySetting is the singleton delivery-rules row (id "default").
type NotifySetting struct {
	ent.Schema
}

// Fields of NotifySetting.
func (NotifySetting) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.Bool("quiet_enabled").Default(false),
		field.String("quiet_start").Default("22:00"),
		field.String("quiet_end").Default("07:00"),
		field.String("timezone").Default("UTC"),
		field.Bool("storm_enabled").Default(true),
		field.Int("storm_window_sec").Default(60),
		field.Int("storm_max").Default(1),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Annotations of NotifySetting.
func (NotifySetting) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "notify_settings"}}
}

// NotifyHold is one deferred external delivery waiting for a digest flush.
type NotifyHold struct {
	ent.Schema
}

// Fields of NotifyHold.
func (NotifyHold) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("channel_id").NotEmpty(),
		field.String("title").NotEmpty(),
		field.String("body").Default(""),
		field.String("reason").NotEmpty(), // quiet | storm
		field.String("group_key").NotEmpty(),
		field.Time("created_at").Default(time.Now),
	}
}

// Indexes of NotifyHold.
func (NotifyHold) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("reason", "created_at"),
		index.Fields("channel_id", "group_key"),
	}
}

// Annotations of NotifyHold.
func (NotifyHold) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "notify_holds"}}
}

// NotifyDelivery records one immediate external send for storm counting.
type NotifyDelivery struct {
	ent.Schema
}

// Fields of NotifyDelivery.
func (NotifyDelivery) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Immutable().NotEmpty(),
		field.String("channel_id").NotEmpty(),
		field.String("title").NotEmpty(),
		field.Time("sent_at").Default(time.Now),
	}
}

// Indexes of NotifyDelivery.
func (NotifyDelivery) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("channel_id", "title", "sent_at"),
		index.Fields("sent_at"),
	}
}

// Annotations of NotifyDelivery.
func (NotifyDelivery) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "notify_deliveries"}}
}

package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type SystemSetting struct{ ent.Schema }

func (SystemSetting) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (SystemSetting) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Time("setup_completed_at").Optional().Nillable(),
		field.Bool("public_registration_enabled").Default(true),
		field.Bool("require_email_verification_on_signup").Default(false),
		field.Int("usage_retention_days").Default(90).Positive(),
	}
}

type AuditEvent struct{ ent.Schema }

func (AuditEvent) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Int64("actor_user_id").Optional().Nillable(),
		field.String("target_type"),
		field.Int64("target_id"),
		field.String("action"),
		field.JSON("changes_json", map[string]any{}).Optional(),
		field.String("ip_address").Optional().Nillable(),
		field.String("user_agent").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (AuditEvent) Edges() []ent.Edge {
	return []ent.Edge{edge.To("actor", User.Type).Field("actor_user_id").Unique()}
}

func (AuditEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("created_at"),
		index.Fields("target_type", "target_id", "created_at"),
	}
}

type EncryptionMetadata struct{ ent.Schema }

func (EncryptionMetadata) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (EncryptionMetadata) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.String("database_instance_id").Unique().Immutable(),
		field.Int("format_version").Default(1),
		field.Bytes("check_nonce").Sensitive(),
		field.Bytes("check_ciphertext").Sensitive(),
	}
}

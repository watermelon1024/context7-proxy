package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type APIKey struct{ ent.Schema }

func (APIKey) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Int64("user_id"),
		field.String("name"),
		field.String("key_hint"),
		field.Bytes("key_hash").Unique().Sensitive(),
		field.Enum("status").Values("active", "disabled").Default("active"),
		field.Time("expires_at").Optional().Nillable(),
		field.Time("last_used_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("revoked_at").Optional().Nillable(),
	}
}

func (APIKey) Edges() []ent.Edge {
	return []ent.Edge{edge.From("user", User.Type).Ref("api_keys").Field("user_id").Required().Unique()}
}

func (APIKey) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id", "created_at")}
}

type UpstreamCredential struct{ ent.Schema }

func (UpstreamCredential) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (UpstreamCredential) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.String("name"),
		field.Enum("provider").Values("context7").Default("context7"),
		field.Enum("credential_type").Values("api_key").Default("api_key"),
		field.Int("secret_format_version").Default(1),
		field.Bytes("secret_nonce").Optional().Nillable().Sensitive(),
		field.Bytes("secret_ciphertext").Optional().Nillable().Sensitive(),
		field.Enum("status").Values("active", "disabled", "error", "retired").Default("active"),
		field.Int("priority").Default(0),
		field.Int("max_concurrency").Default(0).NonNegative(),
		field.Time("cooldown_until").Optional(),
		field.Int("rate_limit_strikes").Default(0).NonNegative(),
		field.Time("last_used_at").Optional().Nillable(),
		field.Time("last_error_at").Optional().Nillable(),
		field.String("last_error_message").Optional().Nillable(),
	}
}

func (UpstreamCredential) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status", "priority"), index.Fields("status", "cooldown_until")}
}

type UsageEvent struct{ ent.Schema }

func (UsageEvent) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.String("request_id").Unique(),
		field.Int64("user_id").Optional().Nillable(),
		field.Int64("api_key_id").Optional().Nillable(),
		field.Int64("upstream_credential_id").Optional().Nillable(),
		field.Enum("operation").Values("library_search", "context", "cli_event"),
		field.String("library_id").Optional().Nillable(),
		field.Int64("request_bytes").Default(0).NonNegative(),
		field.Int("status_code"),
		field.Bool("success"),
		field.Int64("latency_ms").Default(0).NonNegative(),
		field.Int64("response_bytes").Default(0).NonNegative(),
		field.String("error_code").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (UsageEvent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).Field("user_id").Unique(),
		edge.To("api_key", APIKey.Type).Field("api_key_id").Unique(),
		edge.To("upstream_credential", UpstreamCredential.Type).
			Field("upstream_credential_id").Unique(),
	}
}

func (UsageEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("created_at"),
		index.Fields("user_id", "created_at"),
		index.Fields("api_key_id", "created_at"),
		index.Fields("upstream_credential_id", "created_at"),
	}
}

type UsageDailyRollup struct{ ent.Schema }

func (UsageDailyRollup) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (UsageDailyRollup) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Time("bucket_date"),
		field.Int64("user_id").Optional().Nillable(),
		field.Int64("api_key_id").Optional().Nillable(),
		field.Int64("upstream_credential_id").Optional().Nillable(),
		field.Enum("operation").Values("library_search", "context", "cli_event"),
		field.Int("status_code"),
		field.Int64("request_count").Default(0).NonNegative(),
		field.Int64("success_count").Default(0).NonNegative(),
		field.Int64("error_count").Default(0).NonNegative(),
		field.Int64("response_bytes_sum").Default(0).NonNegative(),
		field.Int64("latency_ms_sum").Default(0).NonNegative(),
	}
}

func (UsageDailyRollup) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).Field("user_id").Unique(),
		edge.To("api_key", APIKey.Type).Field("api_key_id").Unique(),
		edge.To("upstream_credential", UpstreamCredential.Type).
			Field("upstream_credential_id").Unique(),
	}
}

func (UsageDailyRollup) Indexes() []ent.Index {
	return []ent.Index{index.Fields("bucket_date"), index.Fields("user_id", "bucket_date")}
}

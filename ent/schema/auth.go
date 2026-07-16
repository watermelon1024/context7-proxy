package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type User struct{ ent.Schema }

func (User) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (User) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.String("email").Unique(),
		field.Time("email_verified_at").Optional().Nillable(),
		field.Time("email_verification_required_at").Optional().Nillable(),
		field.String("display_name").Default(""),
		field.String("password_hash").Optional().NotEmpty().Sensitive(), // the zero-value of string is "", and empty string is not allowed, so we don't need to use Nillable() here
		field.Enum("role").Values("user", "admin").Default("user"),
		field.Enum("status").Values("active", "disabled", "deleted").Default("active"),
		field.Enum("disabled_reason").Values("admin", "provider_login_disabled").Optional(), // empty string is not allowed, so it is safe to treat empty string as NULL, we don't need to use Nillable() here
		field.Int64("disabled_provider_config_id").Optional().Positive(),
		// using when disabled_reason='provider_login_disabled',
		// for DB NULL, Ent will use zero-value, which is 0, and we limit positive int for provider_config_id, so 0 is safe to use as NULL, we don't need to use Nillable() here
		field.Time("deleted_at").Optional().Nillable(),
	}
}

func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("disabled_provider_config", AuthProviderConfig.Type).
			Field("disabled_provider_config_id").Unique(),
		edge.To("identities", AuthIdentity.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("sessions", PanelSession.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("api_keys", APIKey.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

type AuthIdentity struct{ ent.Schema }

func (AuthIdentity) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (AuthIdentity) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Int64("user_id"),
		field.Enum("provider").Values("github", "oidc"),
		field.Int64("provider_config_id"),
		field.String("provider_subject"),
		field.String("email_at_login").Optional().NotEmpty(),
		field.JSON("metadata_json", map[string]any{}).Optional(),
	}
}

func (AuthIdentity) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("identities").Field("user_id").Required().Unique(),
		edge.From("provider_config", AuthProviderConfig.Type).
			Ref("identities").Field("provider_config_id").Required().Unique(),
	}
}

func (AuthIdentity) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider_config_id", "provider_subject").Unique(),
		index.Fields("user_id", "provider_config_id").Unique(),
	}
}

type AuthProviderConfig struct{ ent.Schema }

func (AuthProviderConfig) Mixin() []ent.Mixin { return []ent.Mixin{TimeMixin{}} }

func (AuthProviderConfig) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Enum("provider").Values("local", "github", "oidc"),
		field.String("name"),
		field.String("issuer_url").Optional().NotEmpty(),
		field.String("client_id").Optional().NotEmpty(),
		field.Int("secret_format_version").Optional().Positive(),
		field.Bytes("client_secret_nonce").Optional().Sensitive(), // the zero-value of []byte is nil, so we don't need to use Nillable() here
		field.Bytes("client_secret_ciphertext").Optional().Sensitive(),
		field.JSON("scopes_json", []string{}).Optional(),
		field.Bool("login_enabled").Default(false),
		field.Bool("linking_enabled").Default(false),
	}
}

func (AuthProviderConfig) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("identities", AuthIdentity.Type),
		edge.From("disabled_users", User.Type).Ref("disabled_provider_config"),
	}
}

func (AuthProviderConfig) Indexes() []ent.Index {
	return []ent.Index{index.Fields("provider").Unique()}
}

type PanelSession struct{ ent.Schema }

func (PanelSession) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Bytes("token_hash").Unique().Sensitive(),
		field.Int64("user_id"),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("last_authenticated_at").Default(time.Now),
		field.Time("last_seen_at").Default(time.Now),
		field.Time("expires_at"),
		field.Time("revoked_at").Optional().Nillable(),
		field.String("ip_address").Default(""),
		field.String("user_agent").Default(""),
	}
}

func (PanelSession) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("sessions").Field("user_id").Required().Unique(),
	}
}

func (PanelSession) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id", "revoked_at"), index.Fields("expires_at")}
}

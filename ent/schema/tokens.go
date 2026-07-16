package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type OAuthState struct{ ent.Schema }

func (OAuthState) Fields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Bytes("state_hash").Unique().Sensitive(),
		field.Bytes("browser_binding_hash").Sensitive(),
		field.Enum("provider").Values("github", "oidc"),
		field.Int64("provider_config_id"),
		field.String("redirect_uri"),
		field.String("return_path").Optional().Nillable(),
		field.String("code_verifier").Optional().Nillable().Sensitive(),
		field.Bytes("oidc_nonce_hash").Optional().Nillable().Sensitive(),
		field.Enum("intent").Values("login", "bind", "reauth"),
		field.Int64("user_id").Optional().Nillable(),
		field.Int64("panel_session_id").Optional().Nillable(),
		field.Time("expires_at"),
		field.Time("consumed_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (OAuthState) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("provider_config", AuthProviderConfig.Type).
			Field("provider_config_id").Required().Unique(),
		edge.To("user", User.Type).Field("user_id").Unique(),
		edge.To("panel_session", PanelSession.Type).Field("panel_session_id").Unique(),
	}
}

type EmailVerificationToken struct{ ent.Schema }

func (EmailVerificationToken) Fields() []ent.Field {
	return verificationTokenFields()
}

func (EmailVerificationToken) Edges() []ent.Edge {
	return []ent.Edge{edge.To("user", User.Type).Field("user_id").Required().Unique()}
}

func (EmailVerificationToken) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id", "created_at")}
}

type PasswordResetToken struct{ ent.Schema }

func (PasswordResetToken) Fields() []ent.Field {
	return verificationTokenFields()
}

func (PasswordResetToken) Edges() []ent.Edge {
	return []ent.Edge{edge.To("user", User.Type).Field("user_id").Required().Unique()}
}

func (PasswordResetToken) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id", "created_at")}
}

func verificationTokenFields() []ent.Field {
	return []ent.Field{
		idField(),
		field.Int64("user_id"),
		field.Bytes("token_hash").Unique().Sensitive(),
		field.Time("expires_at"),
		field.Time("consumed_at").Optional().Nillable(),
		field.Time("revoked_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// The OAuth authorization server's state: the apps that registered, each
// person's approval of an app, the codes an approval hands out, and the
// tokens a code is exchanged for. Codes and tokens are kept as hashes.
func createOAuthTables(ctx context.Context) error {
	if err := schema.Create(ctx, "oauth_clients", func(table *schema.Blueprint) {
		table.ID()
		table.String("client_id").Length(64).Unique()
		table.String("name")
		table.JSONB("redirect_uris")
		table.TimestampsTZ()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "oauth_grants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("oauth_client_id").Constrained().CascadeOnDelete()
		table.String("scopes")
		table.TimestampTZ("last_used_at").Nullable()
		table.TimestampsTZ()
		table.Unique("user_id", "oauth_client_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "oauth_codes", func(table *schema.Blueprint) {
		table.ID()
		table.Char("code_hash").Length(64).Unique()
		table.ForeignID("oauth_grant_id").Constrained().CascadeOnDelete()
		table.String("scopes")
		table.Text("redirect_uri")
		table.String("code_challenge").Length(128)
		table.TimestampTZ("expires_at")
		table.TimestampTZ("created_at")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "oauth_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.Char("token_hash").Length(64).Unique()
		table.ForeignID("oauth_grant_id").Constrained().CascadeOnDelete()
		table.String("kind").Length(16)
		table.String("family").Length(32).Index()
		table.String("scopes")
		table.TimestampTZ("expires_at")
		table.TimestampTZ("used_at").Nullable()
		table.TimestampTZ("created_at")
	})
}

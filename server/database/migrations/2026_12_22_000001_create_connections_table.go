package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A person's link to a provider's API that the server syncs from: the
// provider's tokens, encrypted, how the last sync went, and where each of its
// data types has got to.
func createConnectionsTable(ctx context.Context) error {
	return schema.Create(ctx, "connections", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("provider").Length(32)
		table.String("provider_user_id").Nullable()
		table.Text("access_token")
		table.Text("refresh_token").Nullable()
		table.TimestampTZ("token_expires_at").Nullable()
		table.Text("scopes")
		table.String("status").Length(16)
		table.JSONB("cursors").Default("{}")
		table.TimestampTZ("sync_started_at").Nullable()
		table.TimestampTZ("last_sync_at").Nullable()
		table.Text("last_error").Nullable()
		table.TimestampsTZ()
		table.Unique("user_id", "provider")
	})
}

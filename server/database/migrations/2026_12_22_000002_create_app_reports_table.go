package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Crash and diagnostic reports an app sends about itself, as it sent them.
func createAppReportsTable(ctx context.Context) error {
	return schema.Create(ctx, "app_reports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("oauth_client_id").Nullable().Constrained().NullOnDelete()
		table.String("kind").Length(16)
		table.JSONB("payload")
		table.TimestampTZ("created_at")

		table.Index("user_id", "created_at")
	})
}

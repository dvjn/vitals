package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// When the client showed it holds a token, by first using the access token of
// its pair. Whether earlier tokens were used isn't known, so they count as
// received.
func addReceivedAtToOAuthTokensTable(ctx context.Context) error {
	if err := schema.Alter(ctx, "oauth_tokens", func(table *schema.Blueprint) {
		table.TimestampTZ("received_at").Nullable()
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `update oauth_tokens set received_at = created_at`)
	return err
}

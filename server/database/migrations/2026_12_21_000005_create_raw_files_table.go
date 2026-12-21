package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A source's original file, such as an activity's FIT file, stored once per
// person by the SHA-256 of its bytes.
func createRawFilesTable(ctx context.Context) error {
	return schema.Create(ctx, "raw_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Char("sha256").Length(64)
		table.BigInteger("size")
		table.String("media_type")
		table.String("name")
		table.TimestampTZ("created_at")
		table.Unique("user_id", "sha256")
	})
}

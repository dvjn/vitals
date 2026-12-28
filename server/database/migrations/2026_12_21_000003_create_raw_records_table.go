package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRawRecordsTable(ctx context.Context) error {
	return schema.Create(ctx, "raw_records", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("source").Length(64)
		table.String("kind").Length(64)
		table.String("external_id")
		table.Integer("revision")
		table.Boolean("deleted")
		table.JSONB("payload")
		table.Char("content_hash").Length(64)
		table.TimestampTZ("recorded_at").Nullable()
		table.TimestampTZ("created_at")

		table.Unique("user_id", "source", "kind", "external_id", "revision")
		table.Index("user_id", "source", "kind", "recorded_at")
	})
}

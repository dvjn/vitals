package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// What a person uploaded from a source, and what reading it into the raw store did.
func createImportsTable(ctx context.Context) error {
	return schema.Create(ctx, "imports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("kind").Length(32)
		table.String("name")
		table.BigInteger("size")
		table.String("path")
		table.String("status").Length(16)
		table.Integer("created").Default(0)
		table.Integer("updated").Default(0)
		table.Integer("deleted").Default(0)
		table.Integer("unchanged").Default(0)
		table.Integer("skipped").Default(0)
		table.Integer("unreadable").Default(0)
		table.Text("error").Nullable()
		table.TimestampTZ("started_at").Nullable()
		table.TimestampTZ("finished_at").Nullable()
		table.TimestampsTZ()
		table.Index("user_id", "created_at")
	})
}

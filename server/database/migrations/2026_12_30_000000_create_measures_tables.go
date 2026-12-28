package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The measures tables are all worked out from raw_records and can be rebuilt
// from it.
func createMeasuresTables(ctx context.Context) error {
	// Days, in UTC, whose raw records changed since they were last read. A
	// record without a time is on the day -infinity, here and in raw_days.
	if err := schema.Create(ctx, "stale_days", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("source").Length(64)
		table.String("kind").Length(64)
		table.Date("day")
		table.Boolean("rebuild")

		table.Index("user_id", "rebuild", "id")
		table.Index("user_id", "source", "kind", "day")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "raw_days", func(table *schema.Blueprint) {
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("source").Length(64)
		table.String("kind").Length(64)
		table.Date("day")
		table.BigInteger("records")
		table.TimestampTZ("last_received_at")

		table.Primary("user_id", "source", "kind", "day")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "measure_totals", func(table *schema.Blueprint) {
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("measure").Length(64)
		table.TimestampTZ("starts_at")
		table.String("source").Length(64)
		table.String("kind").Length(64)
		table.String("origin")
		table.BigInteger("count")
		table.Double("sum")
		table.Double("min")
		table.Double("max")

		table.Primary("user_id", "measure", "starts_at", "source", "kind", "origin")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "recorded_sessions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("type").Length(16)
		table.String("source").Length(64)
		table.String("kind").Length(64)
		table.String("external_id")
		table.BigInteger("record_id")
		table.TimestampTZ("recorded_at")
		table.TimestampTZ("starts_at")
		table.TimestampTZ("ends_at")
		table.Integer("utc_offset").Nullable()
		table.String("origin")
		table.JSONB("details")

		table.Unique("user_id", "source", "kind", "external_id")
		table.Index("user_id", "type", "starts_at")
		table.Index("user_id", "source", "kind", "recorded_at")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "measure_builds", func(table *schema.Blueprint) {
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Integer("version")
		table.Primary("user_id")
	}); err != nil {
		return err
	}
	// Few records have later revisions, so telling which are current by this
	// index costs next to nothing.
	if _, err := db.Exec(ctx, `
		create index raw_records_later_revisions_index on raw_records (user_id, source, kind, external_id, revision)
		where revision > 1`); err != nil {
		return err
	}
	// By default Postgres looks at a large table again only once a tenth of
	// it has changed, and until then reads a new kind as if it held nothing.
	_, err := db.Exec(ctx, `alter table raw_records set (autovacuum_analyze_scale_factor = 0.01)`)
	return err
}

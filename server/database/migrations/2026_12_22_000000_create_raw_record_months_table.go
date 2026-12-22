package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// How many rows the raw store holds of each kind by the month they were
// recorded in, kept as rows are stored so the counts never need the whole
// store read. A month is months since year 0 in UTC, or -1 for rows without
// a time. Records counts first revisions; deleted, the records whose latest
// revision deletes them, counted in the month of that revision.
func createRawRecordMonthsTable(ctx context.Context) error {
	err := schema.Create(ctx, "raw_record_months", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("source").Length(64)
		table.String("kind").Length(64)
		table.Integer("month")
		table.BigInteger("rows")
		table.BigInteger("records")
		table.BigInteger("deleted")
		table.Unique("user_id", "source", "kind", "month")
	})
	if err != nil {
		return err
	}
	// The rows already stored.
	_, err = db.Exec(ctx, `
		insert into raw_record_months (user_id, source, kind, month, rows, records, deleted)
		select user_id, source, kind,
			coalesce((extract(year from recorded_at at time zone 'UTC') * 12
				+ extract(month from recorded_at at time zone 'UTC') - 1)::int, -1),
			count(*), count(*) filter (where revision = 1),
			count(*) filter (where deleted and not exists (
				select 1 from raw_records n
				where n.user_id = r.user_id and n.source = r.source and n.kind = r.kind
					and n.external_id = r.external_id and n.revision = r.revision + 1
			))
		from raw_records r
		group by 1, 2, 3, 4`)
	return err
}

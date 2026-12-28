package migrations

import (
	"context"

	"go.laravel.com/db"
)

// By default Postgres clears a table's deleted rows only once they are a
// fifth of it. Until then a query that starts where many were deleted, such
// as for a kind's first record, looks each of them up in the table.
func vacuumRawRecordsSooner(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		alter table raw_records set (autovacuum_vacuum_scale_factor = 0, autovacuum_vacuum_threshold = 10000)`)
	return err
}

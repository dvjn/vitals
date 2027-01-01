package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// An upload is one import. One recorded twice, when Postgres dropped the
// connection, keeps the later row, which is the one its job reads.
func makeImportPathsUnique(ctx context.Context) error {
	if _, err := db.Exec(ctx, `
		delete from imports using imports later
		where later.path = imports.path and later.id > imports.id`); err != nil {
		return err
	}
	return schema.Alter(ctx, "imports", func(table *schema.Blueprint) {
		table.Unique("path")
	})
}

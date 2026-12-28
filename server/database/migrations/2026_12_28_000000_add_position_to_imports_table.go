package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Where reading an import has got to, so another run goes on from there; and
// the errors kept so far that weren't written for people, replaced.
func addPositionToImportsTable(ctx context.Context) error {
	if err := schema.Alter(ctx, "imports", func(table *schema.Blueprint) {
		table.String("reader").Length(32).Nullable()
		table.BigInteger("position").Default(0)
		table.BigInteger("checksum").Default(0)
		table.Integer("stalls").Default(0)
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		update imports set error = 'Something went wrong on the server. Upload it again.'
		where status = 'failed' and error is not null
			and error not like 'Interrupted.%' and error not like 'Found no activities.csv%'
			and error <> 'activities.csv has no header row.' and error not like '%isn''t a readable zip archive.'`)
	return err
}

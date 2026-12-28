package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Sync errors kept in a provider's own words aren't for people. The next sync
// says how it went.
func clearRawConnectionErrors(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		update connections set last_error = null
		where last_error like 'Sync failed:%' or last_error like 'Some data didn''t sync:%'`)
	return err
}

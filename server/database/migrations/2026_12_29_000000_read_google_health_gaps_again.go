package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Google Health's steps and distance were read with gaps where the API cut
// its pages off, and its breathing rates in sleep all kept as one record, for
// want of an id in their names. Their history is read again from the start;
// what's stored already stays as it is.
func readGoogleHealthGapsAgain(ctx context.Context) error {
	if _, err := db.Exec(ctx, `
		delete from raw_records
		where user_id in (select id from users) and source = 'google_health' and kind = 'respiratory_rate_sleep_summary' and external_id = 'dataPoints'`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		update connections set cursors = cursors - 'steps' - 'distance' - 'respiratory-rate-sleep-summary'
		where provider = 'google_health'`)
	return err
}

package listeners

import (
	"context"

	"go.laravel.com/queue"

	"app/events"
	"app/jobs"
)

// ReadStoredRecords queues reading a person's stored records into measures.
func ReadStoredRecords(ctx context.Context, e events.RecordsStored) error {
	_, err := queue.Dispatch(ctx, jobs.ReadMeasures{UserID: e.UserID})
	return err
}

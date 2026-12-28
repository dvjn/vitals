package jobs

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/connections"
	"app/connections/providers"
	"app/models"
)

// SyncConnection runs a sync of a person's connection to a provider, and
// queues the next run while history remains to read.
type SyncConnection struct {
	ConnectionID int64
}

func (SyncConnection) JobName() string { return "connections.sync" }

// A run stops reading history after ten minutes; the rest is the time a
// last request and its backoff may take. Another attempt goes on when the
// worker was killed.
func (SyncConnection) JobOptions() queue.Options {
	return queue.Options{Timeout: 20 * time.Minute, Tries: 3, Backoff: []time.Duration{time.Minute}}
}

func (j SyncConnection) Handle(ctx context.Context) error {
	conn, err := model.Find[models.Connection](ctx, j.ConnectionID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	provider := providers.Find(conn.Provider)
	if provider == nil {
		return queue.Delete()
	}
	more, err := connections.Sync(ctx, provider, conn.ID)
	if err != nil || !more {
		return err
	}
	_, err = queue.Dispatch(ctx, SyncConnection{ConnectionID: conn.ID})
	return err
}

// SyncInterval is how often the scheduler syncs each connection.
const SyncInterval = 3 * time.Hour

// QueueConnectionSyncs queues a sync of each connection not synced for
// SyncInterval, except those waiting to be connected again.
func QueueConnectionSyncs(ctx context.Context) error {
	// A few minutes' slack, so a sync that ran just after the last
	// schedule's runs again on the next.
	ids, err := db.Select[int64](ctx, `
		select id from connections
		where status <> ? and (last_sync_at is null or last_sync_at < ?)
		order by id`,
		models.ConnectionRelink, date.Now(ctx).Add(-SyncInterval+5*time.Minute))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := queue.Dispatch(ctx, SyncConnection{ConnectionID: id}); err != nil {
			return err
		}
	}
	return nil
}

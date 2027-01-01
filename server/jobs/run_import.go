package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/archives"
	"app/models"
)

// RunImport reads an uploaded archive into the raw store.
type RunImport struct {
	ImportID int64
}

func (RunImport) JobName() string { return "imports.run" }

// A large Takeout takes hours to read. Its attempts are for waiting behind
// another import, for going on after a worker stopped, and for errors of the
// server's; archives.Run gives up on an import that doesn't move.
func (RunImport) JobOptions() queue.Options {
	return queue.Options{
		Timeout:  12 * time.Hour,
		RetryFor: archives.KeptFor,
		Backoff:  []time.Duration{importWait},
	}
}

// importWait is how long an import waits before looking again whether the
// ones ahead of it are done, or before trying again after an error.
const importWait = 15 * time.Second

func (j RunImport) Handle(ctx context.Context) error {
	imp, err := model.Find[models.Import](ctx, j.ImportID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	if imp.Status == models.ImportDone || imp.Status == models.ImportFailed {
		// A worker killed just as the import ended may have left its uploads.
		if err := storage.DeleteDirectory(ctx, imp.Path); err != nil {
			return err
		}
		return queue.Delete()
	}
	behind, err := archives.Behind(ctx, &imp)
	if err != nil {
		return err
	}
	if behind {
		return queue.Release(importWait)
	}
	err = archives.Run(ctx, &imp)
	if errors.Is(err, archives.ErrStopped) {
		return queue.Release(0)
	}
	return err
}

// Failed fails an import whose job is gone, so the ones behind it go on.
func (j RunImport) Failed(ctx context.Context, _ error) error {
	return archives.Fail(ctx, j.ImportID)
}

// QueueImport records uploads kept at the import's path as an import, and
// queues reading them.
func QueueImport(ctx context.Context, imp models.Import) error {
	// Laravel runs an insert again when the connection drops before its
	// answer. The path is unique, so the second finds the first's row.
	imp, _, err := model.FirstOrCreate[models.Import](ctx, db.Values{"path": imp.Path}, db.Values{
		"user_id": imp.UserID,
		"kind":    imp.Kind,
		"name":    imp.Name,
		"size":    imp.Size,
		"status":  models.ImportQueued,
	})
	if err != nil {
		return err
	}
	if _, err := queue.Dispatch(ctx, RunImport{ImportID: imp.ID}); err != nil {
		return errors.Join(err, archives.Fail(ctx, imp.ID))
	}
	return nil
}

// jobDue is how long an import's job may take to be queued after the import.
const jobDue = time.Minute

// QueueLostImports queues the imports left without a job, as when the server
// stopped or lost Postgres between recording one and queuing its job.
func QueueLostImports(ctx context.Context) error {
	// Only jobs kept in Postgres can be looked up.
	queues := config.From(ctx).Queue
	if queues.Connections[queues.Default].Driver != "database" {
		return nil
	}
	ids, err := db.Select[int64](ctx, `
		select id from imports
		where status = ? and updated_at < ? and not exists (
			select 1 from jobs
			where payload::json->>'job' = ? and payload::json->'data'->>'ImportID' = imports.id::text
		)
		order by id`,
		models.ImportQueued, date.Now(ctx).Add(-jobDue), RunImport{}.JobName())
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := queue.Dispatch(ctx, RunImport{ImportID: id}); err != nil {
			return err
		}
	}
	return nil
}

package archives

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/models"
)

// stallAfter is how long a running import may go without its counts moving
// before it counts as interrupted. Each batch moves them within seconds.
const stallAfter = 30 * time.Minute

// Interrupted is the reason an import that stopped partway fails with.
const Interrupted = "Interrupted. Upload it again to read it."

// QueuedFor is how long an import may stay queued. One left longer lost its
// job, and would hold up the ones behind it.
const QueuedFor = 7 * 24 * time.Hour

// FailInterrupted fails the imports whose reading stopped partway, as when
// the worker reading them was stopped, and those queued longer than
// QueuedFor, and deletes their uploads. Reading an archive again is safe,
// since the raw store keeps only what changed.
func FailInterrupted(ctx context.Context) error {
	now := date.Now(ctx)
	stalled, err := model.Query[models.Import]().
		WhereEq("status", models.ImportRunning).
		WhereLt("updated_at", now.Add(-stallAfter)).
		Get(ctx)
	if err != nil {
		return err
	}
	lost, err := model.Query[models.Import]().
		WhereEq("status", models.ImportQueued).
		WhereLt("created_at", now.Add(-QueuedFor)).
		Get(ctx)
	if err != nil {
		return err
	}
	for _, imp := range append(stalled, lost...) {
		if err := failInterrupted(ctx, &imp); err != nil {
			return err
		}
	}
	return nil
}

// FailQueued fails an import that's still queued, as when its job failed or
// couldn't be queued, and deletes its uploads.
func FailQueued(ctx context.Context, id int64) error {
	imp, err := model.Query[models.Import]().WhereEq("id", id).WhereEq("status", models.ImportQueued).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return failInterrupted(ctx, &imp)
}

func failInterrupted(ctx context.Context, imp *models.Import) error {
	if err := model.Update(ctx, imp, db.Values{
		"status":      models.ImportFailed,
		"error":       Interrupted,
		"finished_at": date.Now(ctx),
	}); err != nil {
		return err
	}
	return storage.DeleteDirectory(ctx, imp.Path)
}

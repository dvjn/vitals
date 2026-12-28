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

// Interrupted is the reason an import that can't go on fails with.
const Interrupted = "Interrupted. Upload it again to read it."

// KeptFor is how long an import may go without moving. Its job goes on with it
// whenever a worker runs, so one left longer lost its job, and would hold up
// the ones behind it.
const KeptFor = 7 * 24 * time.Hour

// FailInterrupted fails the imports that lost their jobs, and deletes their
// uploads. Reading an archive again is safe, since the raw store keeps only
// what changed.
func FailInterrupted(ctx context.Context) error {
	lost, err := unfinished().WhereLt("updated_at", date.Now(ctx).Add(-KeptFor)).Get(ctx)
	if err != nil {
		return err
	}
	for _, imp := range lost {
		if err := failInterrupted(ctx, &imp); err != nil {
			return err
		}
	}
	return nil
}

// Fail fails an import that isn't finished, as when its job failed or
// couldn't be queued, and deletes its uploads.
func Fail(ctx context.Context, id int64) error {
	imp, err := unfinished().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return failInterrupted(ctx, &imp)
}

func unfinished() *model.Builder[models.Import] {
	return model.Query[models.Import]().WhereIn("status", []string{models.ImportQueued, models.ImportRunning})
}

func failInterrupted(ctx context.Context, imp *models.Import) error {
	if err := model.Update(ctx, imp, db.Values{
		"status":      models.ImportFailed,
		"error":       Interrupted,
		"finished_at": date.Now(ctx),
		"reader":      nil,
	}); err != nil {
		return err
	}
	return storage.DeleteDirectory(ctx, imp.Path)
}

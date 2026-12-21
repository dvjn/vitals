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
const Interrupted = "Interrupted. Upload the archive again to read it."

// FailInterrupted fails the imports whose reading stopped partway, as when
// the worker reading them was stopped, and deletes their archives. Reading an
// archive again is safe, since the raw store keeps only what changed.
func FailInterrupted(ctx context.Context) error {
	stalled, err := model.Query[models.Import]().
		WhereEq("status", models.ImportRunning).
		WhereLt("updated_at", date.Now(ctx).Add(-stallAfter)).
		Get(ctx)
	if err != nil {
		return err
	}
	for _, imp := range stalled {
		if err := model.Update(ctx, &imp, db.Values{
			"status":      models.ImportFailed,
			"error":       Interrupted,
			"finished_at": date.Now(ctx),
		}); err != nil {
			return err
		}
		if exists, err := storage.Exists(ctx, imp.Path); err != nil {
			return err
		} else if exists {
			if err := storage.Delete(ctx, imp.Path); err != nil {
				return err
			}
		}
	}
	return nil
}

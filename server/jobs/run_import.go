package jobs

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/archives"
	"app/models"
)

// RunImport reads an uploaded archive into the raw store.
type RunImport struct {
	ImportID int64
}

func (RunImport) JobName() string { return "imports.run" }

// A large Takeout takes hours to read; a failed one is recorded on the
// import rather than retried.
func (RunImport) JobOptions() queue.Options {
	return queue.Options{Timeout: 12 * time.Hour}
}

func (j RunImport) Handle(ctx context.Context) error {
	imp, err := model.Find[models.Import](ctx, j.ImportID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	// A retry of a job whose import has since finished or been failed as
	// interrupted has nothing left to read.
	if imp.Status == models.ImportDone || imp.Status == models.ImportFailed {
		return queue.Delete()
	}
	return archives.Run(ctx, &imp)
}

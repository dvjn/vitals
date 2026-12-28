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

// A large Takeout takes hours to read. The attempts are for waiting behind
// another import, and for errors before reading starts: once it has started,
// how it goes is recorded on the import, and no attempt reads it again.
func (RunImport) JobOptions() queue.Options {
	return queue.Options{
		Timeout:   12 * time.Hour,
		RetryFor:  archives.QueuedFor,
		MaxErrors: 3,
		Backoff:   []time.Duration{importWait},
	}
}

// importWait is how long an import waits before looking again whether the
// ones ahead of it are done.
const importWait = 15 * time.Second

func (j RunImport) Handle(ctx context.Context) error {
	imp, err := model.Find[models.Import](ctx, j.ImportID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	if imp.Status != models.ImportQueued {
		return queue.Delete()
	}
	behind, err := archives.Behind(ctx, &imp)
	if err != nil {
		return err
	}
	if behind {
		return queue.Release(importWait)
	}
	return archives.Run(ctx, &imp)
}

// Failed fails an import whose reading never started, so the ones behind it
// go on.
func (j RunImport) Failed(ctx context.Context, _ error) error {
	return archives.FailQueued(ctx, j.ImportID)
}

package jobs

import (
	"context"
	"errors"
	"time"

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

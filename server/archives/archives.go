// Package archives reads the archives people export from their sources into
// the raw store: a Strava account archive, or a Google Takeout of Google
// Health and Fit.
package archives

import (
	"archive/zip"
	"context"
	"fmt"
	"os"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/actions"
	"app/models"
)

// The kinds of archive, which are also the sources their records are stored
// under.
const (
	Strava  = "strava"
	Takeout = "google-takeout"
)

// Kinds lists every kind of archive an import may be.
var Kinds = []string{Strava, Takeout}

var readers = map[string]func(context.Context, *zip.Reader, *sink) error{
	Strava:  readStrava,
	Takeout: readTakeout,
}

// batchSize is how many records go to the raw store at a time; the import's
// counts move after each batch.
const batchSize = 500

// Run reads an import's archive into the raw store and records how it went.
// A problem with the archive fails the import, with the reason on it; the
// error Run returns is one of recording that. The archive is deleted once
// read, since the raw store and its files keep what it held.
func Run(ctx context.Context, imp *models.Import) error {
	if err := model.Update(ctx, imp, db.Values{"status": models.ImportRunning, "started_at": date.Now(ctx)}); err != nil {
		return err
	}

	s := &sink{imp: imp}
	readErr := read(ctx, imp, s)
	if readErr == nil {
		readErr = s.flush(ctx)
	}

	values := s.counts()
	values["finished_at"] = date.Now(ctx)
	if readErr != nil {
		values["status"] = models.ImportFailed
		values["error"] = readErr.Error()
	} else {
		values["status"] = models.ImportDone
	}
	if err := model.Update(ctx, imp, values); err != nil {
		return err
	}
	return storage.Delete(ctx, imp.Path)
}

func read(ctx context.Context, imp *models.Import, s *sink) error {
	reader, ok := readers[imp.Kind]
	if !ok {
		return fmt.Errorf("Unknown kind of archive %q.", imp.Kind)
	}
	path, err := storage.Path(ctx, imp.Path)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		return fmt.Errorf("The file isn't a readable zip archive: %w", err)
	}
	return reader(ctx, archive, s)
}

// sink takes an archive's records in batches into the raw store, under the
// import's person and kind, and keeps the import's counts.
type sink struct {
	imp     *models.Import
	batch   []actions.RawInput
	result  actions.RawResult
	skipped int
}

func (s *sink) add(ctx context.Context, record actions.RawInput) error {
	s.batch = append(s.batch, record)
	if len(s.batch) < batchSize {
		return nil
	}
	return s.flush(ctx)
}

func (s *sink) skip() { s.skipped++ }

// flush stores the batch and moves the import's counts, so its page shows
// progress while a long archive is read.
func (s *sink) flush(ctx context.Context) error {
	if len(s.batch) == 0 {
		return nil
	}
	result, err := actions.StoreRawRecords(ctx, s.imp.UserID, s.imp.Kind, s.batch)
	if err != nil {
		return err
	}
	s.batch = s.batch[:0]
	s.result.Created += result.Created
	s.result.Updated += result.Updated
	s.result.Deleted += result.Deleted
	s.result.Unchanged += result.Unchanged
	return model.Update(ctx, s.imp, s.counts())
}

func (s *sink) counts() db.Values {
	return db.Values{
		"created":   s.result.Created,
		"updated":   s.result.Updated,
		"deleted":   s.result.Deleted,
		"unchanged": s.result.Unchanged,
		"skipped":   s.skipped,
	}
}

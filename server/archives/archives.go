// Package archives reads what people export from their sources into the raw
// store: a Strava account archive or activity files, or a Google Takeout of
// Google Health and Fit.
package archives

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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

var readers = map[string]func(context.Context, []entry, *sink) error{
	Strava:  readStrava,
	Takeout: readTakeout,
}

// batchSize is how many records go to the raw store at a time; the import's
// counts move after each batch.
const batchSize = 5000

// Run reads an import's uploads into the raw store and records how it went.
// A problem with them fails the import, with the reason on it; the error Run
// returns is one of recording that. The uploads are deleted once read, since
// the raw store and its files keep what they held. Only a queued import is
// read, and only by the first Run to take it.
func Run(ctx context.Context, imp *models.Import) error {
	taken, err := take(ctx, imp)
	if err != nil || !taken {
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
	return storage.DeleteDirectory(ctx, imp.Path)
}

// take marks a queued import running, and says whether this call did.
func take(ctx context.Context, imp *models.Import) (bool, error) {
	now := date.Now(ctx)
	n, err := db.Table("imports").WhereEq("id", imp.ID).WhereEq("status", models.ImportQueued).
		Update(ctx, db.Values{"status": models.ImportRunning, "started_at": now, "updated_at": now})
	return n > 0, err
}

// Behind says whether an earlier import of the same person and kind is
// queued or running. Those are read one at a time, in the order they were
// uploaded: they may hold the same records, and the latest revision of each
// has to be the later upload's.
func Behind(ctx context.Context, imp *models.Import) (bool, error) {
	return model.Query[models.Import]().
		WhereEq("user_id", imp.UserID).
		WhereEq("kind", imp.Kind).
		WhereLt("id", imp.ID).
		WhereIn("status", []string{models.ImportQueued, models.ImportRunning}).
		Exists(ctx)
}

func read(ctx context.Context, imp *models.Import, s *sink) error {
	reader, ok := readers[imp.Kind]
	if !ok {
		return fmt.Errorf("Unknown kind of archive %q.", imp.Kind)
	}
	root, err := storage.Path(ctx, imp.Path)
	if err != nil {
		return err
	}
	entries, closeAll, err := uploadEntries(root)
	defer closeAll()
	if err != nil {
		return err
	}
	return reader(ctx, entries, s)
}

// entry is one file an import holds: an uploaded file, or a file inside an
// uploaded zip, named by its path there.
type entry struct {
	Name string
	Dir  bool
	open func() (io.ReadCloser, error)
}

func (e entry) Open() (io.ReadCloser, error) { return e.open() }

var zipMagic = []byte("PK\x03\x04")

// uploadEntries lists the files of an import's uploads, which sit under root
// one to a directory, in upload order: each zip's entries, and each other
// file as itself.
func uploadEntries(root string) ([]entry, func(), error) {
	var uploads []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			uploads = append(uploads, p)
		}
		return err
	})
	var opened []io.Closer
	closeAll := func() {
		for _, c := range opened {
			c.Close()
		}
	}
	if err != nil {
		return nil, closeAll, err
	}
	slices.SortFunc(uploads, func(a, b string) int {
		return uploadIndex(root, a) - uploadIndex(root, b)
	})

	var entries []entry
	for _, p := range uploads {
		file, err := os.Open(p)
		if err != nil {
			return nil, closeAll, err
		}
		opened = append(opened, file)
		head := make([]byte, len(zipMagic))
		n, _ := io.ReadFull(file, head)
		if n == len(zipMagic) && bytes.Equal(head, zipMagic) {
			info, err := file.Stat()
			if err != nil {
				return nil, closeAll, err
			}
			archive, err := zip.NewReader(file, info.Size())
			if err != nil {
				return nil, closeAll, fmt.Errorf("%s isn't a readable zip archive: %w", filepath.Base(p), err)
			}
			for _, f := range archive.File {
				entries = append(entries, entry{Name: f.Name, Dir: f.FileInfo().IsDir(), open: func() (io.ReadCloser, error) { return f.Open() }})
			}
			continue
		}
		if filepath.Ext(p) == ".zip" {
			return nil, closeAll, fmt.Errorf("%s isn't a readable zip archive.", filepath.Base(p))
		}
		entries = append(entries, entry{Name: filepath.Base(p), open: func() (io.ReadCloser, error) { return os.Open(p) }})
	}
	return entries, closeAll, nil
}

// uploadIndex is the position of an upload, from the numbered directory it
// sits in.
func uploadIndex(root, p string) int {
	rel, _ := filepath.Rel(root, p)
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	n, _ := strconv.Atoi(first)
	return n
}

// sink takes an archive's records in batches into the raw store, under the
// import's person and kind, and keeps the import's counts.
type sink struct {
	imp     *models.Import
	batch   []actions.RawInput
	result  actions.RawResult
	skipped int
	// unreadable counts the activity files kept without a summary.
	unreadable int
	// files are the activity files this import recorded, by hash.
	files map[string]bool
}

func (s *sink) add(ctx context.Context, record actions.RawInput) error {
	s.batch = append(s.batch, record)
	if len(s.batch) < batchSize {
		return nil
	}
	return s.flush(ctx)
}

func (s *sink) skip() { s.skipped++ }

// repeat counts a record an archive holds twice, stored once, as unchanged.
func (s *sink) repeat() { s.result.Unchanged++ }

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
		"created":    s.result.Created,
		"updated":    s.result.Updated,
		"deleted":    s.result.Deleted,
		"unchanged":  s.result.Unchanged,
		"skipped":    s.skipped,
		"unreadable": s.unreadable,
	}
}

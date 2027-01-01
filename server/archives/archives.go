// Package archives reads what people export from their sources into the raw
// store: a Strava account archive or activity files, or a Google Takeout of
// Google Health and Fit.
package archives

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"

	"app/actions"
	"app/models"
	"app/stopping"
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

// ErrStopped is Run stopping partway because its worker was told to stop. The
// import is queued again, and the next Run goes on from there.
var ErrStopped = errors.New("archives: the worker was told to stop")

// errTaken is another run having taken the import over.
var errTaken = errors.New("archives: another run reads this import now")

// Problem is what's wrong with an upload, in words for the person. Any other
// error reading one is the server's, which the person sees as ServerError.
type Problem string

func (p Problem) Error() string { return string(p) }

// ServerError is the reason an import fails with when the server couldn't
// read it; the log has the details.
const ServerError = "Something went wrong on the server. Upload it again."

// maxStalls is how many runs in a row may end without storing anything, by an
// error or with their worker, before the import fails.
const maxStalls = 3

// Run reads an import's uploads into the raw store and records how it went.
// It takes over an import another run left partway, and goes on from its
// position. A problem with the uploads fails the import, with the reason on
// it. An error of the server's is returned, for the import to be run again,
// until maxStalls. The uploads are deleted once the import is done or failed,
// since the raw store and its files keep what they held.
//
// Only the run that took the import last can store or record anything (see
// sink.flush), so one that lost its job while still reading stops there.
func Run(ctx context.Context, imp *models.Import) error {
	taken, err := take(ctx, imp)
	if err != nil || !taken {
		return err
	}
	if imp.Stalls >= maxStalls {
		slog.ErrorContext(ctx, "import given up after runs that stored nothing", "import", imp.ID, "runs", imp.Stalls, "position", imp.Position)
		return ended(ctx, imp, db.Values{"status": models.ImportFailed, "error": ServerError})
	}

	s := newSink(ctx, imp)
	err = s.readAll(ctx)
	if errors.Is(err, errChanged) {
		slog.WarnContext(ctx, "import read again from its start", "import", imp.ID, "position", imp.Position)
		imp.Position, imp.Checksum = 0, 0
		imp.Created, imp.Updated, imp.Deleted, imp.Unchanged, imp.Skipped, imp.Unreadable = 0, 0, 0, 0, 0, 0
		s = newSink(ctx, imp)
		if err = record(ctx, imp, s.progress()); err == nil {
			err = s.readAll(ctx)
		}
	}

	problem, isProblem := errors.AsType[Problem](err)
	switch {
	case err == nil:
		values := s.counts()
		values["status"] = models.ImportDone
		return ended(ctx, imp, values)
	case errors.Is(err, errTaken):
		return nil
	case errors.Is(err, ErrStopped):
		if err := record(ctx, imp, db.Values{"status": models.ImportQueued, "reader": nil}); err != nil {
			return ignoreTaken(err)
		}
		return ErrStopped
	case isProblem:
		return ended(ctx, imp, db.Values{"status": models.ImportFailed, "error": problem.Error()})
	}
	return fmt.Errorf("reading import %d: %w", imp.ID, err)
}

// take makes this run the import's reader, whether it's queued or another
// run was reading it, and says whether it did. It counts the run before as a
// stall, which storing anything clears.
func take(ctx context.Context, imp *models.Import) (bool, error) {
	now := date.Now(ctx)
	rows, err := db.Select[models.Import](ctx, `
		update imports set status = ?, reader = ?, started_at = coalesce(started_at, ?), updated_at = ?,
			stalls = case when status = ? then stalls + 1 else stalls end
		where id = ? and status in (?, ?)
		returning *`,
		models.ImportRunning, str.Random(32), now, now, models.ImportRunning, imp.ID, models.ImportQueued, models.ImportRunning)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	*imp = rows[0]
	return true, nil
}

// record updates the import, unless another run has taken it.
//
// Laravel runs a statement again when the connection drops before its answer,
// but not in a transaction. An update that lets go of the import would find
// it gone the second time, as if another run had it.
func record(ctx context.Context, imp *models.Import, values db.Values) error {
	values["updated_at"] = date.Now(ctx)
	n, err := db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		return db.Table("imports").WhereEq("id", imp.ID).WhereEq("status", models.ImportRunning).WhereEq("reader", *imp.Reader).
			Update(ctx, values)
	})
	if err == nil && n == 0 {
		return errTaken
	}
	return err
}

func ignoreTaken(err error) error {
	if errors.Is(err, errTaken) {
		return nil
	}
	return err
}

// ended records an import done or failed, and deletes its uploads.
func ended(ctx context.Context, imp *models.Import, values db.Values) error {
	values["finished_at"] = date.Now(ctx)
	values["reader"] = nil
	if err := record(ctx, imp, values); err != nil {
		return ignoreTaken(err)
	}
	return storage.DeleteDirectory(ctx, imp.Path)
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
		return fmt.Errorf("unknown kind of archive %q", imp.Kind)
	}
	root, err := storage.Path(ctx, imp.Path)
	if err != nil {
		return err
	}
	entries, closeAll, err := uploadEntries(ctx, root)
	defer closeAll()
	if err != nil {
		return err
	}
	err = reader(ctx, entries, s)
	if damaged(err) {
		slog.WarnContext(ctx, "import is damaged", "import", imp.ID, "error", err)
		return Damaged
	}
	return err
}

// Damaged is a zip whose contents don't unpack, as after an upload or a
// download cut short.
const Damaged = Problem("The archive is damaged. Download it from the source again, then upload it.")

func damaged(err error) bool {
	_, corrupt := errors.AsType[flate.CorruptInputError](err)
	return corrupt || errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrAlgorithm) ||
		errors.Is(err, io.ErrUnexpectedEOF)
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
func uploadEntries(ctx context.Context, root string) ([]entry, func(), error) {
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
				slog.WarnContext(ctx, "import holds a zip that can't be read", "error", err)
				return nil, closeAll, Problem(filepath.Base(p) + " isn't a readable zip archive.")
			}
			for _, f := range archive.File {
				entries = append(entries, entry{Name: f.Name, Dir: f.FileInfo().IsDir(), open: func() (io.ReadCloser, error) { return f.Open() }})
			}
			continue
		}
		if filepath.Ext(p) == ".zip" {
			return nil, closeAll, Problem(filepath.Base(p) + " isn't a readable zip archive.")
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

// errChanged is an import whose records aren't the ones an earlier run stored
// up to its position, as when a new version of the server reads it otherwise.
var errChanged = errors.New("archives: the records before the import's position changed")

// sink takes an archive's records in batches into the raw store, under the
// import's person and kind, and keeps the import's counts. An archive always
// gives the same records in the same order, so a run going on from another's
// position reads it from the start and passes over what's stored.
type sink struct {
	imp   *models.Import
	stop  <-chan struct{}
	batch []actions.RawInput
	// added counts the records given so far, and sum is their checksum.
	added   int64
	sum     uint32
	result  actions.RawResult
	skipped int
	// unreadable counts the activity files kept without a summary.
	unreadable int
	// files are the activity files this import recorded, by hash.
	files map[string]bool
}

func newSink(ctx context.Context, imp *models.Import) *sink {
	return &sink{
		imp: imp, stop: stopping.Done(ctx),
		result:  actions.RawResult{Created: imp.Created, Updated: imp.Updated, Deleted: imp.Deleted, Unchanged: imp.Unchanged},
		skipped: imp.Skipped, unreadable: imp.Unreadable,
	}
}

// passing says whether what's read now was read and counted by an earlier
// run.
func (s *sink) passing() bool { return s.added < s.imp.Position }

// stopped is ErrStopped once the worker was told to stop. What isn't stored
// yet is read again by the next run.
func (s *sink) stopped() error {
	select {
	case <-s.stop:
		return ErrStopped
	default:
		return nil
	}
}

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

func (s *sink) add(ctx context.Context, record actions.RawInput) error {
	if err := s.stopped(); err != nil {
		return err
	}
	passing := s.passing()
	s.added++
	s.sum = crc32.Update(s.sum, castagnoli, []byte(record.Kind+"\x00"+record.ExternalID+"\x00"))
	s.sum = crc32.Update(s.sum, castagnoli, record.Payload)
	if passing {
		if s.added == s.imp.Position && int64(s.sum) != s.imp.Checksum {
			return errChanged
		}
		return nil
	}
	s.batch = append(s.batch, record)
	if len(s.batch) < batchSize {
		return nil
	}
	return s.flush(ctx)
}

func (s *sink) skip() {
	if !s.passing() {
		s.skipped++
	}
}

// repeat counts a record an archive holds twice, stored once, as unchanged.
func (s *sink) repeat() {
	if !s.passing() {
		s.result.Unchanged++
	}
}

// flush stores the batch and moves the import's counts and position with it,
// both or neither, so its page shows progress while a long archive is read
// and another run can go on from here. It fails with errTaken, storing
// nothing, once another run has the import.
func (s *sink) flush(ctx context.Context) error {
	if len(s.batch) == 0 {
		return nil
	}
	before := s.result
	err := db.Transaction(ctx, func(ctx context.Context) error {
		result, err := actions.StoreRawRecords(ctx, s.imp.UserID, s.imp.Kind, s.batch)
		if err != nil {
			return err
		}
		s.result.Created += result.Created
		s.result.Updated += result.Updated
		s.result.Deleted += result.Deleted
		s.result.Unchanged += result.Unchanged
		values := s.progress()
		values["stalls"] = 0
		return record(ctx, s.imp, values)
	})
	if err != nil {
		s.result = before
		return err
	}
	s.batch = s.batch[:0]
	return nil
}

// readAll reads the import's uploads and stores what they hold.
func (s *sink) readAll(ctx context.Context) error {
	if err := read(ctx, s.imp, s); err != nil {
		return err
	}
	if s.passing() {
		return errChanged
	}
	return s.flush(ctx)
}

// progress is the import's counts and position.
func (s *sink) progress() db.Values {
	values := s.counts()
	values["position"], values["checksum"] = s.added, int64(s.sum)
	return values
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

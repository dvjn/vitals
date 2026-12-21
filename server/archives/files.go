package archives

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
)

// fileRef is how a raw record names a stored original file.
type fileRef struct {
	SHA256 string `json:"sha256"`
	Name   string `json:"name"`
}

// mediaTypes are the original activity files an archive may hold, by
// extension; a gzipped one is stored as it came.
var mediaTypes = map[string]string{
	".fit": "application/vnd.ant.fit",
	".gpx": "application/gpx+xml",
	".tcx": "application/vnd.garmin.tcx+xml",
}

// activityFile reports whether an archive entry is an original activity file,
// plain or gzipped.
func activityFile(name string) bool {
	_, ok := mediaTypes[path.Ext(strings.TrimSuffix(strings.ToLower(name), ".gz"))]
	return ok
}

func mediaType(name string) string {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".gz") {
		return "application/gzip"
	}
	if t, ok := mediaTypes[path.Ext(lower)]; ok {
		return t
	}
	return "application/octet-stream"
}

// rawFilePath is where a person's file with this hash lives on the default
// disk.
func rawFilePath(userID int64, sum string) string {
	return fmt.Sprintf("raw-files/%d/%s/%s", userID, sum[:2], sum)
}

// storeFile keeps an archive entry's bytes once per person, under their
// SHA-256, and returns the reference a raw record holds. An entry already
// stored is only hashed.
func (s *sink) storeFile(ctx context.Context, entry *zip.File) (fileRef, error) {
	hash := sha256.New()
	size, err := copyEntry(entry, hash)
	if err != nil {
		return fileRef{}, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	name := path.Base(entry.Name)
	ref := fileRef{SHA256: sum, Name: name}

	stored := rawFilePath(s.imp.UserID, sum)
	missing, err := storage.Missing(ctx, stored)
	if err != nil {
		return fileRef{}, err
	}
	if missing {
		contents, err := entry.Open()
		if err != nil {
			return fileRef{}, err
		}
		err = storage.WriteStream(ctx, stored, contents)
		contents.Close()
		if err != nil {
			return fileRef{}, err
		}
	}

	_, err = db.Table("raw_files").InsertOrIgnore(ctx, db.Values{
		"user_id":    s.imp.UserID,
		"sha256":     sum,
		"size":       size,
		"media_type": mediaType(name),
		"name":       name,
		"created_at": date.Now(ctx),
	})
	return ref, err
}

func copyEntry(entry *zip.File, to io.Writer) (int64, error) {
	contents, err := entry.Open()
	if err != nil {
		return 0, err
	}
	defer contents.Close()
	return io.Copy(to, contents)
}

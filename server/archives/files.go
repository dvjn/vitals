package archives

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/actions"
)

// fileRef is how a raw record names a stored original file.
type fileRef struct {
	SHA256 string `json:"sha256"`
	Name   string `json:"name"`
	Format string `json:"format,omitempty"`
}

var mediaTypes = map[string]string{
	"fit": "application/vnd.ant.fit",
	"gpx": "application/gpx+xml",
	"tcx": "application/vnd.garmin.tcx+xml",
}

// maxActivityFile is the largest activity file read, after decompressing;
// FIT files of the longest activities are tens of megabytes.
const maxActivityFile = 256 << 20

// rawFilePath is where a person's file with this hash lives on the default
// disk.
func rawFilePath(userID int64, sum string) string {
	return fmt.Sprintf("raw-files/%d/%s/%s", userID, sum[:2], sum)
}

// readActivityFile is an activity file's bytes and name, gunzipped when it
// came gzipped. A gzipped file that doesn't unpack comes back as it is, with
// ok false.
func readActivityFile(e entry) (data []byte, name string, ok bool, err error) {
	contents, err := e.Open()
	if err != nil {
		return nil, "", false, err
	}
	defer contents.Close()
	data, err = io.ReadAll(io.LimitReader(contents, maxActivityFile+1))
	if err != nil {
		return nil, "", false, err
	}
	if len(data) > maxActivityFile {
		return nil, "", false, errTooLarge
	}

	name = path.Base(e.Name)
	gzipped := len(data) > 1 && data[0] == 0x1f && data[1] == 0x8b
	if !gzipped {
		if strings.HasSuffix(strings.ToLower(name), ".gz") {
			name = name[:len(name)-3]
		}
		return data, name, true, nil
	}
	unpacked, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return data, name, false, nil
	}
	plain, err := io.ReadAll(io.LimitReader(unpacked, maxActivityFile+1))
	if err != nil || len(plain) > maxActivityFile {
		return data, name, false, nil
	}
	if strings.HasSuffix(strings.ToLower(name), ".gz") {
		name = name[:len(name)-3]
	}
	return plain, name, true, nil
}

var errTooLarge = errors.New("activity file too large")

// storeBytes keeps a file's bytes once per person, under their SHA-256, and
// returns the reference a raw record holds.
func (s *sink) storeBytes(ctx context.Context, data []byte, name, format string) (fileRef, error) {
	hash := sha256.Sum256(data)
	sum := hex.EncodeToString(hash[:])
	ref := fileRef{SHA256: sum, Name: name, Format: format}
	if s.passing() {
		return ref, nil
	}

	stored := rawFilePath(s.imp.UserID, sum)
	missing, err := storage.Missing(ctx, stored)
	if err != nil {
		return fileRef{}, err
	}
	if missing {
		if err := storage.Put(ctx, stored, data); err != nil {
			return fileRef{}, err
		}
	}

	mediaType, ok := mediaTypes[format]
	if !ok {
		mediaType = "application/octet-stream"
	}
	_, err = db.Table("raw_files").InsertOrIgnore(ctx, db.Values{
		"user_id":    s.imp.UserID,
		"sha256":     sum,
		"size":       len(data),
		"media_type": mediaType,
		"name":       name,
		"created_at": date.Now(ctx),
	})
	return ref, err
}

// storeFile keeps an activity file without reading what it recorded.
func (s *sink) storeFile(ctx context.Context, e entry) (fileRef, error) {
	data, name, _, err := readActivityFile(e)
	if errors.Is(err, errTooLarge) {
		return fileRef{}, errUnreadable
	}
	if err != nil {
		return fileRef{}, err
	}
	return s.storeBytes(ctx, data, name, activityFormat(e.Name))
}

// activityFile stores an original activity file and an "activity_file"
// record of it, keyed by the SHA-256 of its unpacked bytes, so the same file
// exported on its own and found in an archive is one record. The record holds
// the file's reference and what it recorded, or a null summary, counted as
// unreadable, when it can't be read.
func (s *sink) activityFile(ctx context.Context, e entry) (fileRef, error) {
	data, name, unpacked, err := readActivityFile(e)
	if errors.Is(err, errTooLarge) {
		s.skip()
		return fileRef{}, errUnreadable
	}
	if err != nil {
		return fileRef{}, err
	}
	format := activityFormat(e.Name)
	ref, err := s.storeBytes(ctx, data, name, format)
	if err != nil {
		return fileRef{}, err
	}
	if s.files[ref.SHA256] {
		return ref, nil
	}
	if s.files == nil {
		s.files = map[string]bool{}
	}
	s.files[ref.SHA256] = true

	var about *summary
	if unpacked {
		about, _ = summarize(format, data)
	}
	if about == nil {
		if !s.passing() {
			s.unreadable++
		}
	}
	payload, err := json.Marshal(map[string]any{"file": ref, "summary": about})
	if err != nil {
		return fileRef{}, err
	}
	input := actions.RawInput{Kind: "activity_file", ExternalID: ref.SHA256, Payload: payload}
	if about != nil && !about.start.IsZero() {
		at := about.start
		input.RecordedAt = &at
	}
	return ref, s.add(ctx, input)
}

package archives

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"app/actions"
)

// readTakeout stores what it can read of a Google Takeout: each row of a CSV
// file and each element of a JSON array (a JSON file holding one object is
// one record), and each original activity file, stored and named under
// "file". Anything else is skipped and counted.
//
// A record's kind is its file's path in the archive, lowercased, without the
// Takeout folder, its extension or a date in its name, so a metric's monthly
// files share one kind. Its ID is a hash of the kind and the record's time
// fields (fields named like time, date, start or end), numbered when several
// records share them, or of the whole record when it has none; the same
// archive read twice gives the same IDs.
func readTakeout(ctx context.Context, archive *zip.Reader, s *sink) error {
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		kind := takeoutKind(entry.Name)
		var err error
		switch lower := strings.ToLower(entry.Name); {
		case activityFile(lower):
			err = takeoutFile(ctx, s, entry, kind)
		case strings.HasSuffix(lower, ".csv"):
			err = takeoutRows(ctx, s, entry, kind)
		case strings.HasSuffix(lower, ".json"):
			err = takeoutJSON(ctx, s, entry, kind)
		default:
			s.skip()
		}
		if errors.Is(err, errUnreadable) {
			s.skip()
		} else if err != nil {
			return err
		}
	}
	return nil
}

// errUnreadable marks an entry that isn't what its name says; it's skipped.
var errUnreadable = errors.New("unreadable entry")

var (
	datedName = regexp.MustCompile(`[-_ ]?\d{4}-\d{2}(-\d{2})?([-_ ]+\d{4}-\d{2}(-\d{2})?)?$`)
	timeField = regexp.MustCompile(`(?i)time|date|start|end`)
)

// kindLimit is the length of the raw store's kind column.
const kindLimit = 64

func takeoutKind(name string) string {
	name = strings.TrimSuffix(strings.ToLower(name), ".gz")
	name = strings.TrimPrefix(name, "takeout/")
	dir, base := path.Split(name)
	base = strings.TrimSuffix(base, path.Ext(base))
	if trimmed := datedName.ReplaceAllString(base, ""); trimmed != "" {
		base = trimmed
	}
	kind := strings.ReplaceAll(dir+base, " ", "_")
	for len(kind) > kindLimit {
		_, rest, found := strings.Cut(kind, "/")
		if !found {
			return kind[len(kind)-kindLimit:]
		}
		kind = rest
	}
	return kind
}

func takeoutFile(ctx context.Context, s *sink, entry *zip.File, kind string) error {
	ref, err := s.storeFile(ctx, entry)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{"path": entry.Name, "file": ref})
	if err != nil {
		return err
	}
	id := entry.Name
	if len(id) > 255 {
		id = keys{}.next(id)
	}
	return s.add(ctx, actions.RawInput{Kind: kind, ExternalID: id, Payload: payload})
}

func takeoutRows(ctx context.Context, s *sink, entry *zip.File, kind string) error {
	contents, err := entry.Open()
	if err != nil {
		return err
	}
	defer contents.Close()
	rows := csv.NewReader(contents)
	rows.FieldsPerRecord = -1
	rows.LazyQuotes = true
	header, err := rows.Read()
	if err != nil {
		return errUnreadable
	}
	names := columnNames(header)
	ids := keys{}
	for {
		row, err := rows.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			s.skip()
			continue
		}
		record := map[string]any{}
		for i, name := range names {
			if i < len(row) {
				record[name] = row[i]
			}
		}
		if err := s.addTakeout(ctx, kind, record, ids); err != nil {
			return err
		}
	}
}

// jsonLimit is the most of a JSON file read whole, when it isn't an array.
const jsonLimit = 64 << 20

func takeoutJSON(ctx context.Context, s *sink, entry *zip.File, kind string) error {
	contents, err := entry.Open()
	if err != nil {
		return err
	}
	defer contents.Close()
	buffered := bufio.NewReader(contents)
	first, err := firstByte(buffered)
	if err != nil {
		return errUnreadable
	}

	ids := keys{}
	if first != '[' {
		whole, err := io.ReadAll(io.LimitReader(buffered, jsonLimit+1))
		if err != nil || len(whole) > jsonLimit || !json.Valid(whole) {
			return errUnreadable
		}
		return s.addTakeoutJSON(ctx, kind, whole, ids)
	}

	elements := json.NewDecoder(buffered)
	elements.UseNumber()
	if _, err := elements.Token(); err != nil {
		return errUnreadable
	}
	for elements.More() {
		var element json.RawMessage
		if err := elements.Decode(&element); err != nil {
			return errUnreadable
		}
		if err := s.addTakeoutJSON(ctx, kind, element, ids); err != nil {
			return err
		}
	}
	return nil
}

func firstByte(r *bufio.Reader) (byte, error) {
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		if b == 0xEF { // a byte order mark
			if _, err := r.Discard(2); err != nil {
				return 0, err
			}
			continue
		}
		if !strings.ContainsRune(" \t\r\n", rune(b)) {
			return b, r.UnreadByte()
		}
	}
}

func (s *sink) addTakeoutJSON(ctx context.Context, kind string, element json.RawMessage, ids keys) error {
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(element))
	decoder.UseNumber()
	if decoder.Decode(&object) != nil || object == nil {
		return s.addTakeoutRecord(ctx, kind, element, nil, ids)
	}
	return s.addTakeoutRecord(ctx, kind, element, object, ids)
}

func (s *sink) addTakeout(ctx context.Context, kind string, record map[string]any, ids keys) error {
	payload, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return s.addTakeoutRecord(ctx, kind, payload, record, ids)
}

// addTakeoutRecord stores a record, keyed by its time fields, read from its
// top-level fields, or else by its whole content.
func (s *sink) addTakeoutRecord(ctx context.Context, kind string, payload json.RawMessage, fields map[string]any, ids keys) error {
	var key strings.Builder
	key.WriteString(kind)
	input := actions.RawInput{Kind: kind, Payload: payload}

	names := make([]string, 0, len(fields))
	for name := range fields {
		if timeField.MatchString(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		value := scalar(fields[name])
		key.WriteString("\x00" + name + "=" + value)
		if input.RecordedAt == nil {
			input.RecordedAt = parseTime(value)
		}
	}
	if len(names) == 0 {
		key.WriteString("\x00")
		key.Write(payload)
	}

	input.ExternalID = ids.next(key.String())
	return s.add(ctx, input)
}

func scalar(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case nil:
		return ""
	default:
		encoded, _ := json.Marshal(v)
		return string(encoded)
	}
}

// keys hands out a record ID for each key, numbering the key's second and
// later records in the order the file holds them.
type keys map[string]int

func (k keys) next(key string) string {
	sum := sha256.Sum256([]byte(key))
	id := hex.EncodeToString(sum[:20])
	k[id]++
	if n := k[id]; n > 1 {
		id += "#" + strconv.Itoa(n)
	}
	return id
}

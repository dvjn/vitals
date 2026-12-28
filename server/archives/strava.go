package archives

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	"app/actions"
)

// readStrava reads a Strava account archive, Strava's original activity
// files, or a zip of them.
//
// Every original activity file becomes an "activity_file" record (see
// sink.activityFile). An archive, found by its activities.csv, also gives
// each row of that list as an "activity" record keyed by its activity ID,
// with every column as Strava wrote it and its original file, when it has
// one, referenced under "file". Without the list, what isn't an activity
// file is skipped.
//
// The column names follow the account's language and repeat, so a repeated
// name gets "#2", "#3" by position. The ID, date and file name columns are
// found by their English names, falling back to the first and second columns
// and to the value under activities/.
func readStrava(ctx context.Context, entries []entry, s *sink) error {
	list := findStravaList(entries)
	files := map[string]fileRef{}
	for _, e := range entries {
		if e.Dir || (list != nil && e.Name == list.Name) {
			continue
		}
		if err := s.stopped(); err != nil {
			return err
		}
		if activityFormat(e.Name) == "" {
			if list == nil {
				s.skip()
			}
			continue
		}
		ref, err := s.activityFile(ctx, e)
		if errors.Is(err, errUnreadable) {
			continue
		}
		if err != nil {
			return err
		}
		files[e.Name] = ref
	}
	if list == nil {
		if len(files) == 0 {
			return Problem("Found no activities.csv and no FIT, GPX or TCX files. Is it a Strava archive or Strava's activity files?")
		}
		return nil
	}
	return readStravaList(ctx, list, files, s)
}

func readStravaList(ctx context.Context, list *entry, files map[string]fileRef, s *sink) error {
	base := path.Dir(list.Name)
	contents, err := list.Open()
	if err != nil {
		return err
	}
	defer contents.Close()
	rows := csv.NewReader(contents)
	rows.FieldsPerRecord = -1
	rows.LazyQuotes = true

	header, err := rows.Read()
	if err != nil {
		return Problem("activities.csv has no header row.")
	}
	names := columnNames(header)
	id, when, filename := column(names, "Activity ID", 0), column(names, "Activity Date", 1), column(names, "Filename", -1)

	for {
		row, err := rows.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if !badRow(err) {
			return err
		}
		if err != nil {
			s.skip()
			continue
		}
		if id >= len(row) || strings.TrimSpace(row[id]) == "" {
			s.skip()
			continue
		}

		record := map[string]any{}
		for i, name := range names {
			if i < len(row) {
				record[name] = row[i]
			}
		}
		if file := activityFileOf(row, filename); file != "" {
			if ref, ok := files[path.Join(base, file)]; ok {
				record["file"] = ref
			}
		}

		payload, err := json.Marshal(record)
		if err != nil {
			return err
		}
		input := actions.RawInput{Kind: "activity", ExternalID: strings.TrimSpace(row[id]), Payload: payload}
		if when < len(row) {
			input.RecordedAt = parseTime(row[when])
		}
		if err := s.add(ctx, input); err != nil {
			return err
		}
	}
}

// findStravaList is the activities.csv nearest the root.
func findStravaList(entries []entry) *entry {
	var found *entry
	for i := range entries {
		e := &entries[i]
		if strings.EqualFold(path.Base(e.Name), "activities.csv") &&
			(found == nil || strings.Count(e.Name, "/") < strings.Count(found.Name, "/")) {
			found = e
		}
	}
	return found
}

// columnNames are a CSV header's names, with a byte order mark removed and
// repeated names numbered by position: the second "Distance" is "Distance#2".
func columnNames(header []string) []string {
	seen := map[string]int{}
	names := make([]string, len(header))
	for i, name := range header {
		if i == 0 {
			name = strings.TrimPrefix(name, "\ufeff")
		}
		name = strings.TrimSpace(name)
		seen[name]++
		if n := seen[name]; n > 1 {
			name += "#" + strconv.Itoa(n)
		}
		names[i] = name
	}
	return names
}

// column is the position of the first column with the name, or fallback.
func column(names []string, name string, fallback int) int {
	for i, n := range names {
		if strings.EqualFold(n, name) {
			return i
		}
	}
	return fallback
}

// activityFileOf is the row's original file, from its file name column, or
// else the first value under activities/.
func activityFileOf(row []string, filename int) string {
	if filename >= 0 {
		if filename < len(row) {
			return strings.TrimSpace(row[filename])
		}
		return ""
	}
	for _, value := range row {
		if strings.HasPrefix(value, "activities/") && activityFormat(value) != "" {
			return value
		}
	}
	return ""
}

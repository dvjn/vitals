package warehouse

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"app/measures"
)

// sampled is how many of a kind's latest records its fields are read from.
const sampled = 100

// Field is a field of a kind's records, as the latest of them hold it.
type Field struct {
	// Path is the SQL/JSON path of its values.
	Path string `json:"path"`
	// Type is number, text, boolean or null, or several with "or". A number
	// in a text, as some sources send them, is a number.
	Type string `json:"type"`
	// Records is how many of the sampled records hold it.
	Records int `json:"records"`

	types map[string]bool
}

// Fields reads the fields of a kind's latest records, with the latest itself.
func Fields(ctx context.Context, userID int64, source, kind string) (fields []Field, latest *Record, read int, err error) {
	type row struct {
		ID      int64
		Payload db.JSON[json.RawMessage]
	}
	// The latest come straight off the store's index, which keeps those
	// without a time apart: ordering both together would sort the whole kind.
	latestOf := func(which string) ([]row, error) {
		return db.Select[row](ctx, `/* latest records */
			select r.id, r.payload from raw_records r
			where r.user_id = ? and r.source = ? and r.kind = ? and not r.deleted and r.recorded_at `+which+`
				and `+measures.IsLatest+`
			order by r.recorded_at desc limit ?`, userID, source, kind, sampled)
	}
	rows, err := latestOf("is not null")
	if err == nil && len(rows) == 0 {
		rows, err = latestOf("is null")
	}
	if err != nil || len(rows) == 0 {
		return nil, nil, 0, err
	}
	at := map[string]*Field{}
	for _, row := range rows {
		var payload any
		if err := json.Unmarshal(row.Payload.V, &payload); err != nil {
			return nil, nil, 0, err
		}
		seen := map[string]bool{}
		walk("$", payload, func(path, kind string) {
			f, ok := at[path]
			if !ok {
				f = &Field{Path: path, types: map[string]bool{}}
				at[path] = f
			}
			f.types[kind] = true
			if !seen[path] {
				seen[path] = true
				f.Records++
			}
		})
	}
	for _, f := range at {
		types := make([]string, 0, len(f.types))
		for t := range f.types {
			types = append(types, t)
		}
		slices.Sort(types)
		f.Type = strings.Join(types, " or ")
		fields = append(fields, *f)
	}
	slices.SortFunc(fields, func(a, b Field) int { return strings.Compare(a.Path, b.Path) })
	latest, err = Find(ctx, userID, rows[0].ID)
	return fields, latest, len(rows), err
}

// walk calls found with the path and type of every value that isn't an
// object or a list.
func walk(path string, value any, found func(path, kind string)) {
	switch v := value.(type) {
	case map[string]any:
		for key, value := range v {
			walk(path+"."+quoted(key), value, found)
		}
	case []any:
		for _, value := range v {
			walk(path+"[*]", value, found)
		}
	case string:
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			found(path, "number")
		} else if v == "" {
			found(path, "empty")
		} else {
			found(path, "text")
		}
	case float64:
		found(path, "number")
	case bool:
		found(path, "boolean")
	default:
		found(path, "null")
	}
}

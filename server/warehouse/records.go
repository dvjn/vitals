package warehouse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/measures"
)

// Record is a stored record at its latest revision.
type Record struct {
	ID         int64
	Source     string
	Kind       string
	RecordedAt *time.Time
	ReceivedAt time.Time
	Revision   int
	Deleted    bool
	Payload    json.RawMessage
}

// Page is a page of records, and the cursor of the next when there's more.
type Page struct {
	Records []Record
	Next    string
	// Empty is how many of them hold none of the fields asked for.
	Empty int
}

// Query is which of a kind's records to read, and how.
type Query struct {
	Source string
	Kind   string
	// From and To bound when they were recorded; nil is unbounded.
	From, To *time.Time
	// Paths are the SQL/JSON paths of the fields to read in place of the
	// whole payload.
	Paths       []string
	OldestFirst bool
	Cursor      string
	Limit       int
	// Bytes is the most a page's payloads hold together, though a page has
	// at least one record.
	Bytes int
}

// besides is about what a record takes in a page besides its payload.
const besides = 80

// ErrCursor is a cursor that no page gave.
var ErrCursor = errors.New("the cursor isn't one a page gave")

// Records pages through one kind's records in order of when they were
// recorded, without the deleted; those without a time are left out. It walks
// the store's index by time from the cursor, so a page costs the same
// anywhere in millions of rows.
func Records(ctx context.Context, userID int64, q Query) (Page, error) {
	where, order := "", "desc"
	if q.OldestFirst {
		order = "asc"
	}
	args := []any{}
	payload := "r.payload"
	if len(q.Paths) > 0 {
		payload = `(select coalesce(jsonb_object_agg(f.path, case when jsonb_array_length(v.j) = 1 then v.j -> 0 else v.j end), '{}')
			from unnest(?::text[]) as f(path)
			cross join lateral (select jsonb_path_query_array(r.payload, f.path::jsonpath, '{}', true) as j) v
			where jsonb_array_length(v.j) > 0)`
		args = append(args, q.Paths)
	}
	args = append(args, userID, q.Source, q.Kind)
	if q.From != nil {
		where += " and r.recorded_at >= ?"
		args = append(args, *q.From)
	}
	if q.To != nil {
		where += " and r.recorded_at < ?"
		args = append(args, *q.To)
	}
	if q.Cursor != "" {
		at, id, err := decodeCursor(q.Cursor)
		if err != nil {
			return Page{}, err
		}
		if q.OldestFirst {
			where += " and r.recorded_at >= ? and (r.recorded_at, r.id) > (?, ?)"
		} else {
			where += " and r.recorded_at <= ? and (r.recorded_at, r.id) < (?, ?)"
		}
		args = append(args, at, at, id)
	}
	rows, err := db.Select[struct {
		ID         int64
		RecordedAt time.Time
		CreatedAt  time.Time
		Revision   int
		Payload    db.JSON[json.RawMessage]
	}](ctx, `/* page of records */
		select r.id, r.recorded_at, r.created_at, r.revision, `+payload+` as payload from raw_records r
		where r.user_id = ? and r.source = ? and r.kind = ? and r.recorded_at is not null and not r.deleted`+where+`
			and `+measures.IsLatest+`
		order by r.recorded_at `+order+`, r.id `+order+` limit ?`,
		append(args, q.Limit+1)...)
	if err != nil {
		return Page{}, err
	}
	page := Page{Records: make([]Record, 0, min(len(rows), q.Limit))}
	bytes := 0
	for i, row := range rows {
		bytes += len(row.Payload.V) + besides
		if i == q.Limit || i > 0 && bytes > q.Bytes {
			last := page.Records[i-1]
			page.Next = encodeCursor(*last.RecordedAt, last.ID)
			break
		}
		if len(q.Paths) > 0 && string(row.Payload.V) == "{}" {
			page.Empty++
		}
		page.Records = append(page.Records, Record{ID: row.ID, Source: q.Source, Kind: q.Kind,
			RecordedAt: &row.RecordedAt, ReceivedAt: row.CreatedAt, Revision: row.Revision, Payload: row.Payload.V})
	}
	return page, nil
}

// Find is the latest revision of the record that a revision with the id is
// of, or nil when the person holds none.
func Find(ctx context.Context, userID, id int64) (*Record, error) {
	rows, err := db.Select[struct {
		ID         int64
		Source     string
		Kind       string
		RecordedAt *time.Time
		CreatedAt  time.Time
		Revision   int
		Deleted    bool
		Payload    db.JSON[json.RawMessage]
	}](ctx, `/* one record */
		select n.id, n.source, n.kind, n.recorded_at, n.created_at, n.revision, n.deleted, n.payload
		from raw_records r join raw_records n on n.user_id = r.user_id and n.source = r.source
			and n.kind = r.kind and n.external_id = r.external_id
		where r.user_id = ? and r.id = ?
		order by n.revision desc limit 1`, userID, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	r := rows[0]
	return &Record{ID: r.ID, Source: r.Source, Kind: r.Kind, RecordedAt: r.RecordedAt, ReceivedAt: r.CreatedAt,
		Revision: r.Revision, Deleted: r.Deleted, Payload: r.Payload.V}, nil
}

func encodeCursor(at time.Time, id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "\n" + strconv.FormatInt(id, 10)))
}

func decodeCursor(cursor string) (time.Time, int64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, 0, ErrCursor
	}
	at, id, _ := strings.Cut(string(raw), "\n")
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, 0, ErrCursor
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return time.Time{}, 0, ErrCursor
	}
	return t, n, nil
}

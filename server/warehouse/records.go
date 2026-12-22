package warehouse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
)

// KindCount is a kind a person holds with how many rows the store keeps of
// it, every revision and tombstone included.
type KindCount struct {
	Source string     `json:"source"`
	Kind   string     `json:"kind"`
	Rows   int64      `json:"rows"`
	First  *time.Time `json:"first"`
	Last   *time.Time `json:"last"`
}

// countsFor is how long counted kinds are kept; storing records forgets them.
const countsFor = 6 * time.Hour

func countsKey(userID int64) string {
	return fmt.Sprintf("warehouse:counts:%d", userID)
}

// Counts is Kinds with the rows of each. Counting reads every index entry of
// the person's, which takes seconds for millions of rows, so the counts are
// cached until records are stored.
func Counts(ctx context.Context, userID int64) ([]KindCount, error) {
	return cache.Remember(ctx, countsKey(userID), countsFor, func(ctx context.Context) ([]KindCount, error) {
		kinds, err := Kinds(ctx, userID)
		if err != nil {
			return nil, err
		}
		out := make([]KindCount, 0, len(kinds))
		for _, k := range kinds {
			rows, err := db.SelectOne[int64](ctx, `
				select count(*) from raw_records where user_id = ? and source = ? and kind = ?`,
				userID, k.Source, k.Kind)
			if err != nil {
				return nil, err
			}
			out = append(out, KindCount{Source: k.Source, Kind: k.Kind, Rows: rows, First: k.First, Last: k.Last})
		}
		return out, nil
	})
}

// ForgetCounts drops a person's cached counts, as storing records changes them.
func ForgetCounts(ctx context.Context, userID int64) error {
	return cache.Forget(ctx, countsKey(userID))
}

// Record is the latest revision of a stored record.
type Record struct {
	ID         string    `json:"id"`
	RecordedAt time.Time `json:"recorded_at"`
	Revision   int       `json:"revision"`
	Payload    any       `json:"payload"`
}

// Page is a page of records, and the cursor of the next when there's more.
type Page struct {
	Records []Record `json:"records"`
	Next    string   `json:"next,omitempty"`
}

// ErrCursor is a cursor that no page gave.
var ErrCursor = errors.New("the cursor isn't one a page gave")

// Records pages through one kind's records recorded in [from, to), oldest
// first, each at its latest revision and without the deleted. It walks the
// store's index by time from the cursor, so a page costs the same anywhere
// in millions of rows.
func Records(ctx context.Context, userID int64, source, kind string, from, to time.Time, cursor string, limit int) (Page, error) {
	afterAt, afterID := from, ""
	if cursor != "" {
		var err error
		if afterAt, afterID, err = decodeCursor(cursor); err != nil {
			return Page{}, err
		}
	}
	rows, err := db.Select[struct {
		ExternalID string
		RecordedAt time.Time
		Revision   int
		Payload    db.JSON[json.RawMessage]
	}](ctx, `
		select r.external_id, r.recorded_at, r.revision, r.payload from (
			select distinct on (recorded_at, external_id) external_id, recorded_at, revision, deleted, payload
			from raw_records
			where user_id = ? and source = ? and kind = ? and recorded_at >= ? and recorded_at < ?
				and (recorded_at, external_id) > (?, ?)
			order by recorded_at, external_id, revision desc
		) r
		where not r.deleted and not exists (
			select 1 from raw_records n
			where n.user_id = ? and n.source = ? and n.kind = ? and n.external_id = r.external_id and n.revision > r.revision
		)
		order by r.recorded_at, r.external_id
		limit ?`,
		userID, source, kind, afterAt, to, afterAt, afterID, userID, source, kind, limit+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Records: make([]Record, 0, min(len(rows), limit))}
	for i, row := range rows {
		if i == limit {
			last := page.Records[limit-1]
			page.Next = encodeCursor(last.RecordedAt, last.ID)
			break
		}
		var payload any
		decoder := json.NewDecoder(strings.NewReader(string(row.Payload.V)))
		decoder.UseNumber()
		if err := decoder.Decode(&payload); err != nil {
			return Page{}, err
		}
		page.Records = append(page.Records, Record{ID: row.ExternalID, RecordedAt: row.RecordedAt, Revision: row.Revision, Payload: payload})
	}
	return page, nil
}

func encodeCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "\n" + id))
}

func decodeCursor(cursor string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", ErrCursor
	}
	at, id, ok := strings.Cut(string(raw), "\n")
	if !ok {
		return time.Time{}, "", ErrCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, "", ErrCursor
	}
	return t, id, nil
}

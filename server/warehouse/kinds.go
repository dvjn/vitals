// Package warehouse reads the raw store for drawing: which kinds of record a
// person holds and when, what a day and a month hold, and the stored rows
// themselves. It reads what is stored, with plain aggregates for the
// highlights (a day's sum, an average of days), and no scores; a series too
// dense to draw is thinned to stored samples.
package warehouse

import (
	"context"
	"encoding/json"
	"time"
	_ "time/tzdata"

	"go.laravel.com/db"
)

// Kind is one kind of record a person holds from a source, with the earliest
// and latest times its records were recorded at.
type Kind struct {
	Source string     `json:"source"`
	Kind   string     `json:"kind"`
	First  *time.Time `json:"first"`
	Last   *time.Time `json:"last"`
}

// Kinds lists the kinds a person holds, by source and kind. It steps through
// the store's index from one kind to the next, so it reads a few rows a kind
// however many records there are.
func Kinds(ctx context.Context, userID int64) ([]Kind, error) {
	return db.Select[Kind](ctx, `
		with recursive k as (
			(select source, kind from raw_records where user_id = ? order by source, kind limit 1)
			union all
			select n.source, n.kind from k, lateral (
				select source, kind from raw_records
				where user_id = ? and (source, kind) > (k.source, k.kind)
				order by source, kind limit 1
			) n
		)
		select k.source, k.kind,
			(select min(recorded_at) from raw_records r
				where r.user_id = ? and r.source = k.source and r.kind = k.kind) as first,
			(select max(recorded_at) from raw_records r
				where r.user_id = ? and r.source = k.source and r.kind = k.kind) as last
		from k order by k.source, k.kind`, userID, userID, userID, userID)
}

// Latest is the latest time any of the kinds was recorded at, or nil.
func Latest(kinds []Kind) *time.Time {
	var latest *time.Time
	for _, k := range kinds {
		if k.Last != nil && (latest == nil || k.Last.After(*latest)) {
			latest = k.Last
		}
	}
	return latest
}

// names is the kinds as a JSON array of {source, kind}, for a query to join
// with jsonb_to_recordset, so it reads each kind through the store's index.
func names(kinds []Kind) (string, error) {
	type name struct {
		Source string `json:"source"`
		Kind   string `json:"kind"`
	}
	list := make([]name, len(kinds))
	for i, k := range kinds {
		list[i] = name{k.Source, k.Kind}
	}
	encoded, err := json.Marshal(list)
	return string(encoded), err
}

// current is one kind's records recorded in a span of time, as r: each at the
// latest of its revisions recorded in the span, and not deleted. Its
// placeholders are the person, source, kind, start and end. It reads only the
// span's rows, through the store's index by time.
const current = `(
		select distinct on (external_id) external_id, deleted, payload, recorded_at
		from raw_records
		where user_id = ? and source = ? and kind = ? and recorded_at >= ? and recorded_at < ?
		order by external_id, revision desc
	) r where not r.deleted`

// StartOfDay is midnight of the date ("2006-01-02") in the timezone.
func StartOfDay(date string, loc *time.Location) (time.Time, error) {
	return time.ParseInLocation(time.DateOnly, date, loc)
}

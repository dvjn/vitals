package warehouse

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/db"
)

// MaxAggregateDays is the most days one aggregate reads.
const MaxAggregateDays = 400

// DayAggregate is one day's plain aggregates of a kind's values: how many
// there are, and their sum, mean, lowest and highest. Count is of records
// when no value is named.
type DayAggregate struct {
	Date  string   `json:"date"`
	Count int64    `json:"count"`
	Sum   *float64 `json:"sum,omitempty"`
	Avg   *float64 `json:"avg,omitempty"`
	Min   *float64 `json:"min,omitempty"`
	Max   *float64 `json:"max,omitempty"`
}

// FieldPath is the SQL/JSON path of a top-level field of a payload.
func FieldPath(field string) string {
	return `$."` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(field) + `"`
}

// DailyAggregates aggregates a kind's values on each day from first to last
// (dates, "2006-01-02") in the timezone, the days without values left out.
// Its values are what the SQL/JSON path finds in each current record's
// payload, read as numbers; a path that finds several values in a record,
// such as "$.samples[*].beatsPerMinute", counts each. With no path it counts
// records.
func DailyAggregates(ctx context.Context, userID int64, source, kind, path, first, last string, loc *time.Location) ([]DayAggregate, error) {
	start, err := StartOfDay(first, loc)
	if err != nil {
		return nil, errors.New("the first day must be a date, such as 2026-01-31")
	}
	end, err := StartOfDay(last, loc)
	if err != nil {
		return nil, errors.New("the last day must be a date, such as 2026-01-31")
	}
	var bounds []time.Time
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		bounds = append(bounds, day)
		if len(bounds) > MaxAggregateDays {
			return nil, errors.New("a range is at most 400 days")
		}
	}
	if len(bounds) == 0 {
		return nil, errors.New("the last day is before the first")
	}
	bounds = append(bounds, end.AddDate(0, 0, 1))

	args := []any{userID, source, kind, bounds[0], bounds[len(bounds)-1]}
	values, count := `(select null::float8 as x) n`, "count(*)"
	if path != "" {
		values = `jsonb_path_query(r.payload, (?::text || '.double()')::jsonpath, '{}', true) as v(j)
			cross join lateral (select (v.j #>> '{}')::float8 as x) n`
		count = "count(x)"
		args = append(args, path)
	}
	args = append(args, bounds)
	type day struct {
		Bucket int
		Count  int64
		Sum    *float64
		Avg    *float64
		Min    *float64
		Max    *float64
	}
	// A dense kind, such as heart rate every few seconds, holds millions of
	// rows a year; a range too long for it fails fast rather than holding a
	// connection.
	rows, err := db.TransactionValue(ctx, func(ctx context.Context) ([]day, error) {
		if _, err := db.Exec(ctx, `set local statement_timeout = '30s'`); err != nil {
			return nil, err
		}
		return db.Select[day](ctx, `
		select b.bucket, `+count+` as count, sum(x) as sum, avg(x) as avg, min(x) as min, max(x) as max
		from (select r.* from `+current+`) r
		cross join lateral `+values+`
		cross join lateral (select width_bucket(r.recorded_at, ?::timestamptz[]) as bucket) b
		group by b.bucket order by b.bucket`,
			args...)
	})
	if err != nil && strings.Contains(err.Error(), "57014") {
		return nil, errors.New("this kind has too many values to aggregate over that range in time; ask for fewer days")
	}
	if err != nil {
		return nil, err
	}
	out := make([]DayAggregate, 0, len(rows))
	for _, row := range rows {
		if row.Bucket < 1 || row.Bucket >= len(bounds) || row.Count == 0 {
			continue
		}
		out = append(out, DayAggregate{
			Date: bounds[row.Bucket-1].Format(time.DateOnly), Count: row.Count,
			Sum: row.Sum, Avg: row.Avg, Min: row.Min, Max: row.Max,
		})
	}
	return out, nil
}

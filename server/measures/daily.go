package measures

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"time"

	"go.laravel.com/db"
)

// From is where a value was read: a source's kind, and the device or app
// that recorded it.
type From struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Origin string `json:"origin,omitempty"`
}

// Total is the plain aggregates of the values one device or app recorded in
// a stretch of time.
type Total struct {
	From
	Count int64
	Sum   float64
	Min   float64
	Max   float64
}

// Value is the total as the measure's aggregate.
func (t Total) Value(aggregate string) float64 {
	switch aggregate {
	case Sum:
		return t.Sum
	case Min:
		return t.Min
	case Max:
		return t.Max
	}
	return t.Sum / float64(t.Count)
}

// Day is a day's totals, one of each device or app that recorded any. The
// first is the one the day is read from.
type Day struct {
	Date   string
	Totals []Total
}

// Only narrows a measure to a source and an origin; an empty one is any.
type Only struct {
	Source string
	Origin string
}

func (o Only) holds(f From) bool {
	return (o.Source == "" || o.Source == f.Source) && (o.Origin == "" || o.Origin == f.Origin)
}

// Midnight is the start of the day of a moment, in its timezone.
func Midnight(at time.Time) time.Time {
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
}

// Bounds is the starts of the stretches between two times, and the end of
// the last.
func Bounds(from, to time.Time, next func(time.Time) time.Time) []time.Time {
	var out []time.Time
	for at := from; at.Before(to); at = next(at) {
		out = append(out, at)
	}
	return append(out, to)
}

// NextDay is the midnight after one.
func NextDay(at time.Time) time.Time { return at.AddDate(0, 0, 1) }

// kindsOf is a measure's kinds, as columns.
func (m *Measure) kindsOf(civil bool) (sources, kinds []string) {
	sources, kinds = []string{}, []string{}
	for _, r := range m.Readings {
		if r.Civil == civil {
			sources, kinds = append(sources, r.Source), append(kinds, r.Kind)
		}
	}
	return sources, kinds
}

// Daily is a measure's totals on each day from the first to the last, two
// midnights in one timezone, the days without any left out. Each day's are
// ordered by which it's best read from, so a day is never the sum of two
// devices or sources that counted the same steps.
func Daily(ctx context.Context, userID int64, m *Measure, first, last time.Time, only Only) ([]Day, error) {
	bounds := Bounds(first, NextDay(last), NextDay)
	dates := make([]string, len(bounds)-1)
	for i := range dates {
		dates[i] = bounds[i].Format(time.DateOnly)
	}
	timed, err := totals(ctx, userID, m, bounds)
	if err != nil {
		return nil, err
	}
	// A dated value belongs to its date in every timezone.
	utc := make([]time.Time, len(bounds))
	for i, b := range bounds {
		utc[i] = time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	}
	sources, kinds := m.kindsOf(true)
	dated, err := bucketed(ctx, userID, m, sources, kinds, utc)
	if err != nil {
		return nil, err
	}
	var out []Day
	for i, date := range dates {
		day := Day{Date: date}
		for _, t := range slices.Concat(timed[i], dated[i]) {
			if only.holds(t.From) {
				day.Totals = append(day.Totals, t)
			}
		}
		if len(day.Totals) > 0 {
			m.order(day.Totals)
			out = append(out, day)
		}
	}
	return out, nil
}

// totals is the totals of the values with a time in each stretch.
func totals(ctx context.Context, userID int64, m *Measure, bounds []time.Time) ([][]Total, error) {
	sources, kinds := m.kindsOf(false)
	return bucketed(ctx, userID, m, sources, kinds, bounds)
}

type bucketRow struct {
	Bucket int
	Source string
	Kind   string
	Origin string
	Count  int64
	Sum    float64
	Min    float64
	Max    float64
}

func bucketed(ctx context.Context, userID int64, m *Measure, sources, kinds []string, bounds []time.Time) ([][]Total, error) {
	out := make([][]Total, len(bounds)-1)
	if len(sources) == 0 {
		return out, nil
	}
	// Postgres is given the bounds, since it may not know the timezone's name.
	rows, err := db.Select[bucketRow](ctx, `
		select width_bucket(starts_at, ?::timestamptz[]) as bucket, source, kind, origin,
			sum(count)::bigint as count, sum(sum) as sum, min(min) as min, max(max) as max
		from measure_totals
		where user_id = ? and measure = ? and starts_at >= ? and starts_at < ?
			and (source, kind) in (select * from unnest(?::text[], ?::text[]))
		group by 1, 2, 3, 4 order by 1, 2, 3, 4`,
		bounds, userID, m.Name, bounds[0], bounds[len(bounds)-1], sources, kinds)
	return into(out, rows), err
}

func into(out [][]Total, rows []bucketRow) [][]Total {
	for _, r := range rows {
		if r.Bucket >= 1 && r.Bucket <= len(out) {
			out[r.Bucket-1] = append(out[r.Bucket-1], Total{From{r.Source, r.Kind, r.Origin}, r.Count, r.Sum, r.Min, r.Max})
		}
	}
	return out
}

// order puts the total a day is best read from first: by the map's rank,
// then the one with the most.
func (m *Measure) order(totals []Total) {
	place := func(t Total) (rank, index int) {
		for i, r := range m.Readings {
			if r.Source == t.Source && r.Kind == t.Kind {
				return r.Rank, i
			}
		}
		return math.MaxInt, 0
	}
	slices.SortStableFunc(totals, func(a, b Total) int {
		rankA, indexA := place(a)
		rankB, indexB := place(b)
		most := cmp.Compare(b.Count, a.Count)
		if m.Aggregate == Sum {
			most = cmp.Compare(b.Sum, a.Sum)
		}
		return cmp.Or(cmp.Compare(rankA, rankB), most, cmp.Compare(indexA, indexB), cmp.Compare(a.Origin, b.Origin))
	})
}

// Between is a measure's totals in stretches shorter than a day. Each day's
// stretches are read from the device or app its day is read from. Dated
// values have no time, so they aren't among them. With minutes it reads the
// raw records, for short ranges; else the bounds must be quarters of an hour.
func Between(ctx context.Context, userID int64, m *Measure, bounds []time.Time, only Only, minutes bool) ([][]Total, error) {
	first, last := Midnight(bounds[0]), Midnight(bounds[len(bounds)-1].Add(-time.Nanosecond))
	timed, err := totals(ctx, userID, m, Bounds(first, NextDay(last), NextDay))
	if err != nil {
		return nil, err
	}
	best := map[string]From{}
	i := 0
	for day := first; !day.After(last); day = NextDay(day) {
		held := slices.DeleteFunc(timed[i], func(t Total) bool { return !only.holds(t.From) })
		if len(held) > 0 {
			m.order(held)
			best[day.Format(time.DateOnly)] = held[0].From
		}
		i++
	}
	var out [][]Total
	if minutes {
		out, err = raw(ctx, userID, m, bounds)
	} else {
		out, err = totals(ctx, userID, m, bounds)
	}
	if err != nil {
		return nil, err
	}
	for i := range out {
		from := best[bounds[i].Format(time.DateOnly)]
		slices.SortStableFunc(out[i], func(a, b Total) int {
			first := func(t Total) int {
				if t.From == from {
					return 0
				}
				return 1
			}
			return first(a) - first(b)
		})
		out[i] = slices.DeleteFunc(out[i], func(t Total) bool { return !only.holds(t.From) })
		if len(out[i]) > 0 && out[i][0].From != from {
			out[i] = nil
		}
	}
	return out, nil
}

// RawTotals labels the statement that reads totals from the records.
const RawTotals = "raw totals"

// ByPage runs a query that reads a range of raw records with index scans
// off, so that Postgres reads the range's pages in the table's order, many at
// once. The readings of an hour may each be on a page of their own; an index
// scan waits for those one by one, and takes many seconds when none is in
// memory. The query mustn't need an index's order.
func ByPage[T any](ctx context.Context, query func(context.Context) (T, error)) (T, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (T, error) {
		set := func(to string) error {
			_, err := db.Exec(ctx, `select set_config('enable_indexscan', ?, true)`, to)
			return err
		}
		var none T
		if err := set("off"); err != nil {
			return none, err
		}
		out, err := query(ctx)
		if err != nil {
			return none, err
		}
		return out, set("on")
	})
}

// raw reads the totals from the records themselves, each reading of a record
// that holds many at its own time.
func raw(ctx context.Context, userID int64, m *Measure, bounds []time.Time) ([][]Total, error) {
	out := make([][]Total, len(bounds)-1)
	from, to := bounds[0], bounds[len(bounds)-1]
	for _, r := range m.Readings {
		if r.Civil {
			continue
		}
		path, value, at, since := r.Path, `v.j`, `r.recorded_at`, from
		if r.Samples != "" {
			// A record of many readings may begin before the range.
			path, value, at, since = r.Samples, `v.j -> '`+r.Value+`'`, `(v.j ->> '`+r.Time+`')::timestamptz`, from.Add(-time.Hour)
		}
		rows, err := ByPage(ctx, func(ctx context.Context) ([]bucketRow, error) {
			return db.Select[bucketRow](ctx, `/* `+RawTotals+` */
			select width_bucket(at, ?::timestamptz[]) as bucket, ? as source, ? as kind, origin,
				count(*) as count, sum(x) as sum, min(x) as min, max(x) as max
			from (
				select `+at+` as at, `+r.originOf()+` as origin, x.x * ?::float8 as x
				from raw_records r
				cross join lateral jsonb_path_query(r.payload, ?::jsonpath, '{}', true) as v(j)
				cross join lateral (select (jsonb_path_query_first(`+value+`, '$.double()', '{}', true) #>> '{}')::float8 as x) x
				where r.user_id = ? and r.source = ? and r.kind = ? and not r.deleted
					and r.recorded_at >= ? and r.recorded_at < ? and x.x is not null
					and `+r.isValue("x.x")+` and `+IsLatest+`
			) v
			where at >= ? and at < ?
			group by 1, 4 order by 1, 4`,
				bounds, r.Source, r.Kind, r.Factor, path, userID, r.Source, r.Kind, since, to, from, to)
		})
		if err != nil {
			return nil, err
		}
		into(out, rows)
	}
	return out, nil
}

// Latest is the last day, in the timezone, that holds a value of the
// measure, or nil when none does.
func Latest(ctx context.Context, userID int64, m *Measure, loc *time.Location) (*time.Time, error) {
	return edge(ctx, userID, m, loc, "max")
}

// First is the first day that holds one.
func First(ctx context.Context, userID int64, m *Measure, loc *time.Location) (*time.Time, error) {
	return edge(ctx, userID, m, loc, "min")
}

func edge(ctx context.Context, userID int64, m *Measure, loc *time.Location, end string) (*time.Time, error) {
	var out *time.Time
	for _, civil := range []bool{true, false} {
		sources, kinds := m.kindsOf(civil)
		if len(sources) == 0 {
			continue
		}
		at, err := db.SelectOne[*time.Time](ctx, `
			select `+end+`(starts_at) from measure_totals
			where user_id = ? and measure = ? and (source, kind) in (select * from unnest(?::text[], ?::text[]))`,
			userID, m.Name, sources, kinds)
		if err != nil {
			return nil, err
		}
		if at == nil {
			continue
		}
		day := Midnight(at.In(loc))
		if civil {
			u := at.UTC()
			day = time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, loc)
		}
		if out == nil || end == "max" && day.After(*out) || end == "min" && day.Before(*out) {
			out = &day
		}
	}
	return out, nil
}

// Held is a kind of record a person holds: how many current records, on
// which days, and when the last arrived.
type Held struct {
	Source       string
	Kind         string
	Records      int64
	First        *string
	Last         *string
	LastReceived time.Time
}

// Inventory is every kind of record the person holds, from the counts kept
// for each day.
func Inventory(ctx context.Context, userID int64) ([]Held, error) {
	return db.Select[Held](ctx, `
		select source, kind, sum(records)::bigint as records,
			min(nullif(day, '-infinity'))::text as first, max(nullif(day, '-infinity'))::text as last,
			max(last_received_at) as last_received
		from raw_days where user_id = ?
		group by source, kind order by source, kind`, userID)
}

// Origins is which sources, kinds and origins hold a measure, the ones with
// the most days first.
func Origins(ctx context.Context, userID int64, m *Measure) ([]From, error) {
	return db.Select[From](ctx, `
		select source, kind, origin from measure_totals where user_id = ? and measure = ?
		group by source, kind, origin order by count(*) desc, source, kind, origin`, userID, m.Name)
}

// UTCOffset is the offset from UTC of the person's latest record that says
// one, or UTC.
func UTCOffset(ctx context.Context, userID int64) (*time.Location, error) {
	offsets, err := db.Select[int](ctx, `
		select utc_offset from recorded_sessions where user_id = ? and utc_offset is not null
			and starts_at > now() - interval '60 days'
		order by starts_at desc limit 1`, userID)
	if err != nil {
		return nil, err
	}
	if len(offsets) > 0 {
		return Zone(offsets[0]), nil
	}
	for _, k := range []kindKey{{healthConnect, "steps"}, {healthConnect, "heart_rate"}, {googleHealth, "steps"}} {
		rows, err := db.Select[db.JSON[json.RawMessage]](ctx, `
			select payload from raw_records where user_id = ? and source = ? and kind = ? and not deleted and recorded_at is not null
			order by recorded_at desc limit 1`, userID, k.source, k.kind)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		var p struct {
			Offset string `json:"startZoneOffset"`
			Steps  struct {
				Interval googleInterval `json:"interval"`
			} `json:"steps"`
		}
		_ = json.Unmarshal(rows[0].V, &p)
		if offset := offsetSeconds(cmp.Or(p.Offset, p.Steps.Interval.StartUTCOffset)); offset != nil {
			return Zone(*offset), nil
		}
	}
	return time.UTC, nil
}

// Zone is a timezone a fixed number of seconds from UTC, named as "+05:30".
func Zone(offset int) *time.Location {
	if offset == 0 {
		return time.UTC
	}
	return time.FixedZone(time.Unix(0, 0).In(time.FixedZone("", offset)).Format("-07:00"), offset)
}

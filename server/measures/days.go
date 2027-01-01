package measures

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/stopping"
)

// undated is the day of records without a time.
const undated = "-infinity"

// Changed is a raw record that changed: the time it had, and the one it has.
type Changed struct {
	Kind   string
	Before *time.Time
	After  *time.Time
}

type staleDay struct {
	Kind string `json:"k"`
	Day  string `json:"d"`
}

func dayOf(at *time.Time) string {
	if at == nil {
		return undated
	}
	return at.UTC().Format(time.DateOnly)
}

// MarkStale notes the days of changed records to be read again. It's called
// in the transaction that stores them, so none goes unnoticed. Rows are only
// added here, so stores never wait for each other or for a reader.
func MarkStale(ctx context.Context, userID int64, source string, changed []Changed) error {
	days := map[staleDay]bool{}
	for _, c := range changed {
		for _, at := range []*time.Time{c.Before, c.After} {
			if at == nil && (c.Before != nil || c.After != nil) {
				continue
			}
			days[staleDay{c.Kind, dayOf(at)}] = true
			if of, ok := partOf[kindKey{source, c.Kind}]; ok && at != nil {
				// What it's part of began the same day or the one before.
				before := at.AddDate(0, 0, -1)
				days[staleDay{of, dayOf(at)}] = true
				days[staleDay{of, dayOf(&before)}] = true
			}
		}
	}
	if len(days) == 0 {
		return nil
	}
	rows := make([]staleDay, 0, len(days))
	for d := range days {
		rows = append(rows, d)
	}
	slices.SortFunc(rows, func(a, b staleDay) int { return strings.Compare(a.Kind+a.Day, b.Kind+b.Day) })
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		insert into stale_days (user_id, source, kind, day, rebuild)
		select ?, ?, d.k, d.d::date, false from jsonb_to_recordset(?::jsonb) as d(k text, d text)`,
		userID, source, string(encoded))
	return err
}

// Waiting is the people with days left to read, or whose records were read
// by another version of the map.
func Waiting(ctx context.Context) ([]int64, error) {
	return db.Select[int64](ctx, `
		select id from users u
		where exists (select 1 from stale_days s where s.user_id = u.id)
			or (not exists (select 1 from measure_builds b where b.user_id = u.id and b.version = ?)
				and exists (select 1 from raw_records r where r.user_id = u.id))
		order by id`, Version)
}

// Unread is how many days of each kind that holds measures, sleeps or
// workouts are still to be read, when a person's history is being read for
// the first time or again.
func Unread(ctx context.Context, userID int64) (int64, error) {
	built, err := db.SelectOne[bool](ctx, `
		select exists (select 1 from measure_builds where user_id = ? and version = ?)
			or not exists (select 1 from raw_records where user_id = ?)`, userID, Version, userID)
	if err != nil {
		return 0, err
	}
	if !built {
		return 1, nil
	}
	return db.SelectOne[int64](ctx, `select count(*) from stale_days where user_id = ? and rebuild`, userID)
}

// one is the advisory lock that lets one reader at a time write a person's
// measures, so an older reading of a day never replaces a newer one.
const one = `pg_try_advisory_xact_lock(hashtext('measures'), ?::int)`

// Rebuild marks every day of a person's records stale, once for each version
// of the map, or only those of the kinds that changed since the version they
// were read by: kinds that hold measures first, and the newest days first.
// It steps through the store's index from one day that has records to the
// next. It reports whether another reader is at work.
func Rebuild(ctx context.Context, userID int64) (busy bool, err error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		free, err := db.SelectOne[bool](ctx, `select `+one, userID)
		if err != nil || !free {
			return !free, err
		}
		built, err := db.SelectOne[int](ctx, `
			select coalesce(max(version), 0) from measure_builds where user_id = ?`, userID)
		if err != nil || built == Version {
			return false, err
		}
		onlySources, onlyKinds, some := changedSince(built)
		// The days an unfinished rebuild left are still to be read when this
		// one doesn't mark them all.
		if !some {
			if _, err := db.Exec(ctx, `delete from stale_days where user_id = ? and rebuild`, userID); err != nil {
				return false, err
			}
		}
		sources, kinds := mapped()
		var names, from, of []string
		for _, m := range Map {
			for _, r := range m.Readings {
				names, from, of = append(names, m.Name), append(from, r.Source), append(of, r.Kind)
			}
		}
		// What the map no longer reads would stay as it is for good.
		if _, err := db.Exec(ctx, `
			delete from measure_totals where user_id = ?
				and (measure, source, kind) not in (select * from unnest(?::text[], ?::text[], ?::text[]))`,
			userID, names, from, of); err != nil {
			return false, err
		}
		if _, err := db.Exec(ctx, `
			delete from recorded_sessions where user_id = ?
				and (source, kind) not in (select * from unnest(?::text[], ?::text[]))`,
			userID, sources, kinds); err != nil {
			return false, err
		}
		if _, err := db.Exec(ctx, `
			with recursive k as (
				(select source, kind from raw_records where user_id = ? order by source, kind limit 1)
				union all
				select n.source, n.kind from k, lateral (
					select source, kind from raw_records
					where user_id = ? and (source, kind) > (k.source, k.kind)
					order by source, kind limit 1
				) n
			), chosen as (
				select source, kind from k where not ?
				union all
				select * from unnest(?::text[], ?::text[])
			), d as (
				select k.source, k.kind, n.day from chosen k, lateral (
					select (min(recorded_at) at time zone 'UTC')::date as day from raw_records r
					where r.user_id = ? and r.source = k.source and r.kind = k.kind
				) n where n.day is not null
				union all
				select d.source, d.kind, n.day from d, lateral (
					select (min(recorded_at) at time zone 'UTC')::date as day from raw_records r
					where r.user_id = ? and r.source = d.source and r.kind = d.kind
						and r.recorded_at >= ((d.day + 1)::timestamp at time zone 'UTC')
				) n where n.day is not null
			)
			insert into stale_days (user_id, source, kind, day, rebuild)
			select ?, source, kind, day, true from (
				select source, kind, day from d
				union all
				select source, kind, '-infinity'::date from chosen k where exists (
					select 1 from raw_records r
					where r.user_id = ? and r.source = k.source and r.kind = k.kind and r.recorded_at is null
				)
				union all
				-- Days whose records are all gone.
				select source, kind, day from raw_days where user_id = ? and (source, kind) in (select source, kind from chosen)
			) days
			group by source, kind, day
			order by ((source, kind) in (select * from unnest(?::text[], ?::text[]))) desc, source, kind, day desc`,
			userID, userID, some, onlySources, onlyKinds, userID, userID, userID, userID, userID, sources, kinds); err != nil {
			return false, err
		}
		_, err = db.Exec(ctx, `
			insert into measure_builds (user_id, version) values (?, ?)
			on conflict (user_id) do update set version = excluded.version`, userID, Version)
		return false, err
	})
}

const (
	// quick is how long a batch of days should take: under it the next is
	// larger, and well over it smaller.
	quick     = 300 * time.Millisecond
	mostDays  = 64
	mostPause = time.Second
)

// ReadStale reads a person's stale days, a few of one kind at a time, until
// none is left, the time is up or the worker is told to stop. Days that just
// changed come before those of a rebuild, which rests as long as it reads.
// Each batch is a transaction, so a run that stops loses at most one.
func ReadStale(ctx context.Context, userID int64, within time.Duration) error {
	if busy, err := Rebuild(ctx, userID); err != nil || busy {
		return err
	}
	began := time.Now()
	size, last := 1, kindKey{}
	for time.Since(began) < within && !stopping.Told(ctx) {
		start := time.Now()
		read, err := readBatch(ctx, userID, size, last)
		if err != nil {
			return err
		}
		if read == nil {
			return nil
		}
		took := time.Since(start)
		switch {
		case read.kindKey != last:
			size, last = 2, read.kindKey
		case took < quick:
			size = min(size*2, mostDays)
		case took > 3*quick:
			size = max(size/2, 1)
		}
		if read.rebuild {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-stopping.Done(ctx):
			case <-time.After(min(took, mostPause)):
			}
		}
	}
	return nil
}

type batch struct {
	kindKey
	rebuild bool
}

// readBatch reads up to size stale days of one kind, or one of a kind other
// than the last. It's nil when there are none, or another reader is at work.
func readBatch(ctx context.Context, userID int64, size int, last kindKey) (*batch, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*batch, error) {
		free, err := db.SelectOne[bool](ctx, `select `+one, userID)
		if err != nil || !free {
			return nil, err
		}
		next, err := db.Select[struct {
			Source  string
			Kind    string
			Rebuild bool
		}](ctx, `
			select source, kind, rebuild from stale_days where user_id = ? order by rebuild, id limit 1`, userID)
		if err != nil || len(next) == 0 {
			return nil, err
		}
		b := &batch{kindKey{next[0].Source, next[0].Kind}, next[0].Rebuild}
		if b.kindKey != last {
			size = 1
		}
		// A day's notes are deleted before its records are read, and a store
		// that commits after that leaves its own.
		days, err := db.Select[string](ctx, `
			with days as (
				select day from stale_days
				where user_id = ? and source = ? and kind = ? and rebuild = ?
				group by day order by min(id) limit ?
			), gone as (
				delete from stale_days
				where user_id = ? and source = ? and kind = ? and day in (select day from days)
			)
			select day::text from days`,
			userID, b.source, b.kind, b.rebuild, size, userID, b.source, b.kind)
		if err != nil {
			return nil, err
		}
		return b, readDays(ctx, userID, b.kindKey, days)
	})
}

// currentOn is the current records of a kind on days, as r with the day. Its
// placeholders are the days, person, source and kind. Their order keeps each
// day a reading of the index by time, however few records Postgres expects.
const currentOn = `unnest(?::date[]) as d(day) cross join lateral (
		select id, external_id, recorded_at, created_at, payload from raw_records r
		where r.user_id = ? and r.source = ? and r.kind = ? and not r.deleted
			and r.recorded_at >= (d.day::timestamp at time zone 'UTC')
			and r.recorded_at < ((d.day + 1)::timestamp at time zone 'UTC')
			and ` + IsLatest + `
		order by r.recorded_at
	) r`

// IsLatest holds for a record r of raw_records with no later revision. Its
// limit keeps it a look into the small index of later revisions for each
// record, where Postgres might otherwise compare every record with them all.
const IsLatest = `(
		select true from raw_records n
		where n.user_id = r.user_id and n.source = r.source and n.kind = r.kind
			and n.external_id = r.external_id and n.revision > r.revision and n.revision > 1
		limit 1
	) is null`

func readDays(ctx context.Context, userID int64, k kindKey, days []string) error {
	dated := make([]string, 0, len(days))
	for _, day := range days {
		if day != undated {
			dated = append(dated, day)
		}
	}
	if _, err := db.Exec(ctx, `
		delete from raw_days where user_id = ? and source = ? and kind = ? and day = any(?::date[])`,
		userID, k.source, k.kind, days); err != nil {
		return err
	}
	if len(dated) < len(days) {
		if _, err := db.Exec(ctx, `
			insert into raw_days (user_id, source, kind, day, records, last_received_at)
			select user_id, source, kind, '-infinity', count(*), max(created_at) from raw_records r
			where user_id = ? and source = ? and kind = ? and recorded_at is null and not deleted and `+IsLatest+`
			group by user_id, source, kind`, userID, k.source, k.kind); err != nil {
			return err
		}
	}
	if len(dated) == 0 {
		return nil
	}
	if _, err := db.Exec(ctx, `
		insert into raw_days (user_id, source, kind, day, records, last_received_at)
		select ?, ?, ?, d.day, count(*), max(r.created_at) from `+currentOn+`
		group by d.day`,
		userID, k.source, k.kind, dated, userID, k.source, k.kind); err != nil {
		return err
	}
	for _, m := range Of(k.source, k.kind) {
		if err := readTotals(ctx, userID, m, dated); err != nil {
			return err
		}
	}
	return readSessions(ctx, userID, k, dated)
}

// originOf is the SQL for a record's origin.
func (r Reading) originOf() string {
	parts := make([]string, 0, len(r.Origins)+1)
	for _, path := range r.Origins {
		parts = append(parts, fmt.Sprintf(`nullif(r.payload #>> '{%s}', '')`, strings.Join(path, ",")))
	}
	return "left(coalesce(" + strings.Join(append(parts, "'"+r.Origin+"'"), ", ") + "), 255)"
}

// readTotals reads the days' totals over 15 minutes, which every timezone's
// hours and days are made of. A record counts where it starts.
func readTotals(ctx context.Context, userID int64, m Read, days []string) error {
	r := m.Reading
	if _, err := db.Exec(ctx, `
		delete from measure_totals t using unnest(?::date[]) as d(day)
		where t.user_id = ? and t.measure = ? and t.source = ? and t.kind = ?
			and t.starts_at >= (d.day::timestamp at time zone 'UTC')
			and t.starts_at < ((d.day + 1)::timestamp at time zone 'UTC')`,
		days, userID, m.Measure.Name, r.Source, r.Kind); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		insert into measure_totals (user_id, measure, starts_at, source, kind, origin, count, sum, min, max)
		select ?, ?, starts_at, ?, ?, origin, count(*), sum(x), min(x), max(x) from (
			select date_bin('15 minutes', r.recorded_at, 'epoch') as starts_at, `+r.originOf()+` as origin,
				(v.j #>> '{}')::float8 * ?::float8 as x
			from `+currentOn+`
			cross join lateral jsonb_path_query(r.payload, (?::text || '.double()')::jsonpath, '{}', true) as v(j)
		) v
		group by starts_at, origin`,
		userID, m.Measure.Name, r.Source, r.Kind, r.Factor, days, userID, r.Source, r.Kind, r.Path)
	return err
}

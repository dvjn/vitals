package warehouse

import (
	"context"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/measures"
)

// plainField is a part of a path that needs no quotes.
var plainField = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func quoted(field string) string {
	if plainField.MatchString(field) {
		return field
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(field) + `"`
}

// Path is the SQL/JSON path of a field: a path as it is, and else a field's
// name, with dots between those of nested ones.
func Path(field string) string {
	if strings.HasPrefix(field, "$") {
		return field
	}
	path := "$"
	for part := range strings.SplitSeq(field, ".") {
		name, each := strings.CutSuffix(part, "[*]")
		path += "." + quoted(name)
		if each {
			path += "[*]"
		}
	}
	return path
}

// ValidPath says whether Postgres reads the text as an SQL/JSON path. In a
// transaction it's asked in a savepoint, which an invalid one rolls back.
func ValidPath(ctx context.Context, path string) bool {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.SelectOne[string](ctx, `select (?::text)::jsonpath::text`, path)
		return err
	})
	return err == nil
}

// Aggregate is the plain aggregates of a kind's values in one stretch of
// time. Records is how many records are in it, with a value or not.
type Aggregate struct {
	Records int64
	Count   int64
	Sum     *float64
	Min     *float64
	Max     *float64
}

// RawAggregates labels the statement of Aggregates.
const RawAggregates = "raw aggregates"

// Aggregates aggregates a kind's values in each stretch between the bounds.
// Its values are what the SQL/JSON path finds in each current record's
// payload, read as numbers; a path that finds several in a record counts
// each. With no path it counts records.
func Aggregates(ctx context.Context, userID int64, source, kind, path string, bounds []time.Time) ([]Aggregate, error) {
	out := make([]Aggregate, len(bounds)-1)
	args := []any{bounds}
	values := `(select null::float8 as x) v`
	if path != "" {
		values = `(select (j #>> '{}')::float8 as x from jsonb_path_query(r.payload, (?::text || '.double()')::jsonpath, '{}', true) as j) v`
		args = append(args, path)
	}
	type row struct {
		Bucket int
		Aggregate
	}
	rows, err := measures.ByPage(ctx, func(ctx context.Context) ([]row, error) {
		return db.Select[row](ctx, `/* `+RawAggregates+` */
		select width_bucket(r.recorded_at, ?::timestamptz[]) as bucket, count(distinct r.id) as records,
			count(v.x) as count, sum(v.x) as sum, min(v.x) as min, max(v.x) as max
		from raw_records r left join lateral `+values+` on true
		where r.user_id = ? and r.source = ? and r.kind = ? and not r.deleted
			and r.recorded_at >= ? and r.recorded_at < ? and `+measures.IsLatest+`
		group by 1`,
			append(args, userID, source, kind, bounds[0], bounds[len(bounds)-1])...)
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Bucket >= 1 && r.Bucket <= len(out) {
			out[r.Bucket-1] = r.Aggregate
		}
	}
	return out, nil
}

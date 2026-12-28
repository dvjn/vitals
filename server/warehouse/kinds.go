// Package warehouse reads a person's raw records: which kinds they hold and
// when, the records themselves, what a kind's look like, and plain aggregates
// of any number in them. It also makes Home's highlights of their measures.
// It reads stored values and plain aggregates of them, and no scores.
package warehouse

import (
	"context"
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

// Holds is the kind of a source, or nil when the person has no record of it.
// It reads only that kind's ends of the store's index.
func Holds(ctx context.Context, userID int64, source, kind string) (*Kind, error) {
	rows, err := db.Select[Kind](ctx, `/* one kind */
		select k.source, k.kind,
			(select min(recorded_at) from raw_records r
				where r.user_id = k.user_id and r.source = k.source and r.kind = k.kind) as first,
			(select max(recorded_at) from raw_records r
				where r.user_id = k.user_id and r.source = k.source and r.kind = k.kind) as last
		from (select user_id, source, kind from raw_records
			where user_id = ? and source = ? and kind = ? limit 1) k`, userID, source, kind)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// Empty says whether the person has no records.
func Empty(ctx context.Context, userID int64) (bool, error) {
	return db.SelectOne[bool](ctx, `select not exists (select 1 from raw_records where user_id = ?)`, userID)
}

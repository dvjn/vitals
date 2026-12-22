package warehouse

import (
	"context"
	"encoding/json"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/pagination"
)

// Record is one stored revision of a record, as the raw store holds it.
type Record struct {
	ID         int64                    `json:"id"`
	ExternalID string                   `json:"external_id"`
	Revision   int                      `json:"revision"`
	Deleted    bool                     `json:"deleted"`
	RecordedAt *time.Time               `json:"recorded_at"`
	CreatedAt  time.Time                `json:"created_at"`
	Payload    db.JSON[json.RawMessage] `json:"payload"`
}

// Records is a page of a kind's stored rows, every revision: those recorded
// in a span of time, oldest first, or without one the whole kind, newest
// first.
func Records(ctx context.Context, userID int64, source, kind string, from, to *time.Time, page pagination.Page) (*pagination.Paginator[Record], error) {
	q := db.Table("raw_records").
		Select("id", "external_id", "revision", "deleted", "recorded_at", "created_at", "payload").
		Where("user_id", "=", userID).Where("source", "=", source).Where("kind", "=", kind)
	if from != nil && to != nil {
		q = q.Where("recorded_at", ">=", *from).Where("recorded_at", "<", *to).
			OrderByRaw("recorded_at, external_id, revision")
	} else {
		q = q.OrderByRaw("recorded_at desc, external_id desc, revision desc")
	}
	return q.Paginate[Record](ctx, page)
}

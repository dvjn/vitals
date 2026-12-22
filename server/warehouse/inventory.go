package warehouse

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/actions"
)

// Stock is what the warehouse holds of one kind: its counts, when its first
// row was recorded, and how many rows were recorded in each month, as
// [months since year 0, rows] in UTC.
type Stock struct {
	actions.RawKind
	FirstRecordedAt *time.Time `json:"first_recorded_at"`
	Months          [][2]int   `json:"months"`
}

// Inventory is every kind a person holds, from the counts the store keeps as
// rows are stored.
func Inventory(ctx context.Context, userID int64, kinds []Kind) ([]Stock, error) {
	counts, err := actions.RawKinds(ctx, userID)
	if err != nil {
		return nil, err
	}
	months, err := db.Select[struct {
		Source string
		Kind   string
		Month  int
		Rows   int
	}](ctx, `
		select source, kind, month, rows from raw_record_months
		where user_id = ? and month >= 0 and rows > 0
		order by source, kind, month`, userID)
	if err != nil {
		return nil, err
	}

	stock := make([]Stock, len(counts))
	at := map[[2]string]int{}
	for i, k := range counts {
		stock[i] = Stock{RawKind: k, Months: [][2]int{}}
		at[[2]string{k.Source, k.Kind}] = i
	}
	for _, k := range kinds {
		if i, ok := at[[2]string{k.Source, k.Kind}]; ok {
			stock[i].FirstRecordedAt = k.First
		}
	}
	for _, m := range months {
		if i, ok := at[[2]string{m.Source, m.Kind}]; ok {
			stock[i].Months = append(stock[i].Months, [2]int{m.Month, m.Rows})
		}
	}
	return stock, nil
}

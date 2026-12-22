package warehouse

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

// laneLimit is the most stages a night draws.
const laneLimit = 2000

// Lane names a kind that is drawn.
type Lane struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Unit   string `json:"unit"`
	// Metric names the colour it's drawn in.
	Metric string `json:"metric"`
}

// Span is a stored interval, in seconds from the start of what it's drawn in.
type Span struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Label string  `json:"label"`
}

type lane struct {
	kind, label, unit, metric string
	// value is the field of the kind's rows that holds its value.
	value string
}

func (l lane) of(source string) Lane {
	return Lane{Source: source, Kind: l.kind, Label: l.label, Unit: l.unit, Metric: l.metric}
}

// dailyValues is the lane's field of the kind's row on each of the days from
// first, or nil when none of them has one.
func dailyValues(ctx context.Context, userID int64, source string, l lane, first time.Time, days int) ([]*float64, error) {
	rows, err := db.Select[struct {
		RecordedAt time.Time
		Value      *string
	}](ctx, `
		select r.recorded_at, r.payload ->> ?::text as value
		from `+current+`
		order by r.recorded_at, r.external_id`,
		l.value, userID, source, l.kind, first, first.AddDate(0, 0, days))
	if err != nil {
		return nil, err
	}
	var values []*float64
	for _, row := range rows {
		if row.Value == nil {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(*row.Value), 64)
		if err != nil {
			continue
		}
		if values == nil {
			values = make([]*float64, days)
		}
		if i := int(row.RecordedAt.Sub(first).Hours() / 24); i >= 0 && i < days {
			values[i] = &v
		}
	}
	return values, nil
}

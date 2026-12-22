package warehouse

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

// daily are the kinds whose rows a source keeps one of a day, each with the
// field of its rows a month draws.
var daily = []lane{
	{kind: "health.daily_resting_heart_rate", label: "Resting heart rate", unit: "bpm", metric: "hr",
		value: "beats per minute"},
	{kind: "health.daily_heart_rate_variability", label: "Heart rate variability", unit: "ms", metric: "hrv",
		value: "average heart rate variability milliseconds"},
	{kind: "health.daily_readiness", label: "Readiness", unit: "", metric: "run", value: "score"},
	{kind: "health.daily_oxygen_saturation", label: "Oxygen saturation", unit: "%", metric: "sleep",
		value: "average percentage"},
	{kind: "health.daily_respiratory_rate", label: "Respiratory rate", unit: "br/min", metric: "walk",
		value: "breaths per minute"},
	{kind: "health.daily_sleep_temperature_derivations", label: "Sleep temperature", unit: "°C", metric: "other",
		value: "nightly temperature celsius"},
	{kind: "fit.daily_activity_metrics", label: "Step count", unit: "steps", metric: "steps", value: "Step count"},
	{kind: "health.daily_heart_rate_zones"},
	{kind: "health.cardio_load_observed_interval"},
	{kind: "health.cardio_acute_chronic_workload_ratio"},
}

// dailyRows is the rows of the daily kinds dated the date in UTC, each at its
// latest revision.
func dailyRows(ctx context.Context, userID int64, kinds []Kind, date string) ([]DailyRow, error) {
	from, err := StartOfDay(date, time.UTC)
	if err != nil {
		return nil, err
	}
	out := []DailyRow{}
	for _, k := range kinds {
		if _, ok := laneOf(daily, k.Kind); !ok {
			continue
		}
		rows, err := db.Select[struct {
			Payload db.JSON[json.RawMessage]
		}](ctx, `
			select r.payload from `+current+`
			order by r.recorded_at, r.external_id limit 10`,
			userID, k.Source, k.Kind, from, from.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out = append(out, DailyRow{Source: k.Source, Kind: k.Kind, Payload: row.Payload.V})
		}
	}
	return out, nil
}

// Month is what the store holds of a calendar month: which kinds have rows on
// which of its days, and its daily rows' values.
type Month struct {
	// Month is "2006-01"; Days is its dates.
	Month string   `json:"month"`
	Days  []string `json:"days"`
	// Presence is, for each kind with rows in the month, the indexes of the
	// days, in the timezone, it has rows recorded in.
	Presence []Presence `json:"presence"`
	// Dailies is each daily kind's stored value on each day, dated in UTC,
	// or null.
	Dailies []DailyValues `json:"dailies"`
}

type Presence struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Days   []int  `json:"days"`
}

type DailyValues struct {
	Lane
	Field  string     `json:"field"`
	Values []*float64 `json:"values"`
}

// ReadMonth reads the calendar month of the date in the timezone.
func ReadMonth(ctx context.Context, userID int64, kinds []Kind, date string, loc *time.Location) (*Month, error) {
	day, err := StartOfDay(date, loc)
	if err != nil {
		return nil, err
	}
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, loc)
	next := first.AddDate(0, 1, 0)
	month := &Month{Month: first.Format("2006-01"), Presence: []Presence{}, Dailies: []DailyValues{}}
	var bounds []time.Time
	for d := first; d.Before(next); d = d.AddDate(0, 0, 1) {
		month.Days = append(month.Days, d.Format(time.DateOnly))
		bounds = append(bounds, d)
	}
	bounds = append(bounds, next)

	var held []Kind
	for _, k := range kinds {
		if k.First != nil && k.First.Before(next) && !k.Last.Before(first) {
			held = append(held, k)
		}
	}
	if month.Presence, err = presence(ctx, userID, held, bounds); err != nil {
		return nil, err
	}

	utcFirst := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, k := range held {
		l, ok := laneOf(daily, k.Kind)
		if !ok || l.value == "" {
			continue
		}
		values, err := dailyValues(ctx, userID, k.Source, l, utcFirst, len(month.Days))
		if err != nil {
			return nil, err
		}
		if values != nil {
			month.Dailies = append(month.Dailies, DailyValues{Lane: l.of(k.Source), Field: l.value, Values: values})
		}
	}
	return month, nil
}

func presence(ctx context.Context, userID int64, kinds []Kind, bounds []time.Time) ([]Presence, error) {
	out := []Presence{}
	if len(kinds) == 0 {
		return out, nil
	}
	list, err := names(kinds)
	if err != nil {
		return nil, err
	}
	type bound struct {
		Day  int       `json:"day"`
		From time.Time `json:"from"`
		To   time.Time `json:"to"`
	}
	days := make([]bound, len(bounds)-1)
	for i := range days {
		days[i] = bound{i, bounds[i], bounds[i+1]}
	}
	encoded, err := json.Marshal(days)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[struct {
		Source string
		Kind   string
		Day    int
	}](ctx, `
		select k.source, k.kind, d.day
		from jsonb_to_recordset(?::jsonb) as k(source text, kind text),
			jsonb_to_recordset(?::jsonb) as d(day int, "from" timestamptz, "to" timestamptz)
		where exists (
			select 1 from raw_records r
			where r.user_id = ? and r.source = k.source and r.kind = k.kind
				and r.recorded_at >= d."from" and r.recorded_at < d."to"
		)
		order by 1, 2, 3`, list, string(encoded), userID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if n := len(out); n == 0 || out[n-1].Source != row.Source || out[n-1].Kind != row.Kind {
			out = append(out, Presence{Source: row.Source, Kind: row.Kind})
		}
		out[len(out)-1].Days = append(out[len(out)-1].Days, row.Day)
	}
	return out, nil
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

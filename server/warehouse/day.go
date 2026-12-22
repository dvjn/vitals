package warehouse

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

const (
	// SlotSeconds is the width of the slots a day's rows are counted in.
	SlotSeconds = 15 * 60
	// SeriesSeconds is the width of the slices a dense series is thinned to.
	SeriesSeconds = 5 * 60
	// laneLimit is the most bars or spans a lane draws.
	laneLimit = 2000
)

// Day is what the store holds of one day in a timezone.
type Day struct {
	Date string    `json:"date"`
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	// Earlier and Later are the nearest dates before and after with records.
	Earlier *string `json:"earlier"`
	Later   *string `json:"later"`
	// Kinds is every kind with rows recorded in the day.
	Kinds  []DayKind `json:"kinds"`
	Series []Series  `json:"series"`
	Deltas []Deltas  `json:"deltas"`
	Spans  []Spans   `json:"spans"`
	// Dailies is the rows sources keep one of a day, dated this date in UTC.
	Dailies []DailyRow `json:"dailies"`
}

// DayKind is a kind's rows recorded in a day: how many, every revision
// counted, and how many in each slot of the day.
type DayKind struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Rows   int    `json:"rows"`
	Slots  []int  `json:"slots"`
}

// Lane names a kind drawn on the day's timeline.
type Lane struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Unit   string `json:"unit"`
	// Metric names the colour it's drawn in.
	Metric string `json:"metric"`
}

// Series is a kind of sampled values. Each point is [slice, lowest, highest]:
// the lowest and highest of the samples stored in a slice of SeriesSeconds,
// both themselves stored samples.
type Series struct {
	Lane
	Samples int          `json:"samples"`
	Points  [][3]float64 `json:"points"`
}

// Deltas is a kind of amounts over intervals, each bar [start, end, amount]
// as stored, in seconds from the day's start. An amount stored at an instant
// starts and ends there.
type Deltas struct {
	Lane
	Bars      [][3]float64 `json:"bars"`
	Truncated bool         `json:"truncated"`
}

// Span is a stored interval, in seconds from the day's start; one that began
// the day before starts below zero.
type Span struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Label string  `json:"label"`
}

// Spans is a kind of intervals: sleeps, stages, sessions, exercises.
type Spans struct {
	Lane
	Spans     []Span `json:"spans"`
	Truncated bool   `json:"truncated"`
}

// DailyRow is a row a source keeps one of a day, as stored.
type DailyRow struct {
	Source  string          `json:"source"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

// fitValue reads the first value of a Fit data point.
const fitValue = `coalesce(r.payload #>> '{fitValue,0,value,fpVal}', r.payload #>> '{fitValue,0,value,intVal}')`

func field(name string) string { return `r.payload ->> '` + name + `'` }

type lane struct {
	kind, label, unit, metric string
	// value is the SQL of the lane's value or label, as text.
	value string
	// end is the SQL of when a bar or span ends, as text, read as ends says.
	end  string
	ends endAs
}

type endAs int

const (
	endNone endAs = iota
	endTime
	endNanos
	endSeconds
)

var sampled = []lane{
	{kind: "health.heart_rate", label: "Heart rate", unit: "bpm", metric: "hr", value: field("beats per minute")},
	{kind: "fit.heart_rate.bpm", label: "Heart rate", unit: "bpm", metric: "hr", value: fitValue},
	{kind: "health.heart_rate_variability", label: "Heart rate variability", unit: "ms", metric: "hrv",
		value: field("root mean square of successive differences milliseconds")},
	{kind: "health.oxygen_saturation", label: "Oxygen saturation", unit: "%", metric: "sleep",
		value: field("oxygen saturation percentage")},
	{kind: "health.body_temperature", label: "Body temperature", unit: "°C", metric: "other",
		value: field("temperature celsius")},
	{kind: "fit.speed", label: "Speed", unit: "m/s", metric: "run", value: fitValue},
}

var deltas = []lane{
	{kind: "health.steps", label: "Steps", unit: "steps", metric: "steps", value: field("steps")},
	{kind: "fit.step_count.delta", label: "Steps", unit: "steps", metric: "steps", value: fitValue,
		end: field("endTimeNanos"), ends: endNanos},
	{kind: "health.distance", label: "Distance", unit: "m", metric: "ride", value: field("distance")},
	{kind: "fit.distance.delta", label: "Distance", unit: "m", metric: "ride", value: fitValue,
		end: field("endTimeNanos"), ends: endNanos},
	{kind: "health.active_zone_minutes", label: "Active zone minutes", unit: "min", metric: "hr",
		value: field("total minutes")},
}

var spanned = []lane{
	{kind: "health.user_sleeps", label: "Sleep", metric: "sleep", value: field("sleep_type"),
		end: field("sleep_end"), ends: endTime},
	{kind: "health.user_sleep_stages", label: "Sleep stages", metric: "sleep", value: field("sleep_stage_type"),
		end: field("sleep_stage_end"), ends: endTime},
	{kind: "fit.sleep.segment", label: "Sleep segments", metric: "sleep", value: fitValue,
		end: field("endTimeNanos"), ends: endNanos},
	{kind: "activity_file", label: "Activity files", metric: "run", value: `r.payload #>> '{summary,sport}'`,
		end: `r.payload #>> '{summary,elapsed_seconds}'`, ends: endSeconds},
	{kind: "health.user_exercises", label: "Exercises", metric: "run", value: field("activity_name"),
		end: field("exercise_end"), ends: endTime},
	{kind: "fit.session", label: "Sessions", metric: "run", value: field("fitnessActivity"),
		end: field("endTime"), ends: endTime},
	{kind: "fit.activity.segment", label: "Activity segments", metric: "walk", value: fitValue,
		end: field("endTimeNanos"), ends: endNanos},
	{kind: "health.sedentary_period", label: "Sedentary periods", metric: "other", value: `''`,
		end: field("end time"), ends: endTime},
}

func (l lane) of(source string) Lane {
	return Lane{Source: source, Kind: l.kind, Label: l.label, Unit: l.unit, Metric: l.metric}
}

func laneOf(lanes []lane, kind string) (lane, bool) {
	for _, l := range lanes {
		if l.kind == kind {
			return l, true
		}
	}
	return lane{}, false
}

// ReadDay reads the date ("2006-01-02") in the timezone, from the kinds the
// person holds.
func ReadDay(ctx context.Context, userID int64, kinds []Kind, date string, loc *time.Location) (*Day, error) {
	from, err := StartOfDay(date, loc)
	if err != nil {
		return nil, err
	}
	to := from.AddDate(0, 0, 1)
	day := &Day{
		Date: date, From: from, To: to,
		Kinds: []DayKind{}, Series: []Series{}, Deltas: []Deltas{}, Spans: []Spans{}, Dailies: []DailyRow{},
	}

	if day.Kinds, err = dayKinds(ctx, userID, kinds, from, to); err != nil {
		return nil, err
	}
	for _, k := range day.Kinds {
		if l, ok := laneOf(sampled, k.Kind); ok {
			s, err := series(ctx, userID, k.Source, l, from, to)
			if err != nil {
				return nil, err
			}
			if len(s.Points) > 0 {
				day.Series = append(day.Series, s)
			}
		}
		if l, ok := laneOf(deltas, k.Kind); ok {
			d, err := bars(ctx, userID, k.Source, l, from, to)
			if err != nil {
				return nil, err
			}
			if len(d.Bars) > 0 {
				day.Deltas = append(day.Deltas, d)
			}
		}
	}
	// A span may have begun the day before, so every kind held is asked.
	for _, k := range kinds {
		l, ok := laneOf(spanned, k.Kind)
		if !ok || k.First == nil || !k.First.Before(to) || k.Last.Before(from.AddDate(0, 0, -1)) {
			continue
		}
		s, err := spans(ctx, userID, k.Source, l, from, to)
		if err != nil {
			return nil, err
		}
		if len(s.Spans) > 0 {
			day.Spans = append(day.Spans, s)
		}
	}
	if day.Dailies, err = dailyRows(ctx, userID, kinds, date); err != nil {
		return nil, err
	}
	if day.Earlier, day.Later, err = neighbours(ctx, userID, kinds, from, to, loc); err != nil {
		return nil, err
	}
	return day, nil
}

func dayKinds(ctx context.Context, userID int64, kinds []Kind, from, to time.Time) ([]DayKind, error) {
	list, err := names(kinds)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[struct {
		Source string
		Kind   string
		Slot   int
		Rows   int
	}](ctx, `
		select k.source, k.kind, s.slot, s.rows
		from jsonb_to_recordset(?::jsonb) as k(source text, kind text),
		lateral (
			select floor(extract(epoch from r.recorded_at - ?::timestamptz) / ?)::int as slot, count(*) as rows
			from raw_records r
			where r.user_id = ? and r.source = k.source and r.kind = k.kind
				and r.recorded_at >= ? and r.recorded_at < ?
			group by 1
		) s
		order by 1, 2, 3`, list, from, SlotSeconds, userID, from, to)
	if err != nil {
		return nil, err
	}
	slots := (int(to.Sub(from).Seconds()) + SlotSeconds - 1) / SlotSeconds
	out := []DayKind{}
	for _, row := range rows {
		if n := len(out); n == 0 || out[n-1].Source != row.Source || out[n-1].Kind != row.Kind {
			out = append(out, DayKind{Source: row.Source, Kind: row.Kind, Slots: make([]int, slots)})
		}
		k := &out[len(out)-1]
		k.Rows += row.Rows
		if row.Slot >= 0 && row.Slot < slots {
			k.Slots[row.Slot] = row.Rows
		}
	}
	return out, nil
}

// number matches text that reads as a plain decimal number.
const number = `'^-{0,1}[0-9]+(\.[0-9]+){0,1}$'`

func series(ctx context.Context, userID int64, source string, l lane, from, to time.Time) (Series, error) {
	rows, err := db.Select[struct {
		Slot    int
		Lo      float64
		Hi      float64
		Samples int
	}](ctx, `
		select slot, min(v) as lo, max(v) as hi, count(*) as samples from (
			select floor(extract(epoch from r.recorded_at - ?::timestamptz) / ?)::int as slot,
				case when `+l.value+` ~ `+number+` then (`+l.value+`)::float8 end as v
			from `+current+`
		) s
		where v is not null
		group by slot order by slot`, from, SeriesSeconds, userID, source, l.kind, from, to)
	if err != nil {
		return Series{}, err
	}
	s := Series{Lane: l.of(source), Points: make([][3]float64, len(rows))}
	for i, row := range rows {
		s.Samples += row.Samples
		s.Points[i] = [3]float64{float64(row.Slot), row.Lo, row.Hi}
	}
	return s, nil
}

type stored struct {
	RecordedAt time.Time
	Value      *string
	Ends       *string
}

func storedRows(ctx context.Context, userID int64, source string, l lane, from, to time.Time) ([]stored, bool, error) {
	end := l.end
	if l.ends == endNone {
		end = "null::text"
	}
	rows, err := db.Select[stored](ctx, `
		select r.recorded_at, `+l.value+` as value, `+end+` as ends
		from `+current+`
		order by r.recorded_at limit ?`, userID, source, l.kind, from, to, laneLimit+1)
	if err != nil {
		return nil, false, err
	}
	if len(rows) > laneLimit {
		return rows[:laneLimit], true, nil
	}
	return rows, false, nil
}

// ended is when a row that began at start ends, or start.
func (l lane) ended(start time.Time, text *string) time.Time {
	if text == nil {
		return start
	}
	switch l.ends {
	case endTime:
		if at, err := time.Parse(time.RFC3339, *text); err == nil {
			return at
		}
	case endNanos:
		if n, err := strconv.ParseInt(*text, 10, 64); err == nil && n > 0 {
			return time.Unix(0, n)
		}
	case endSeconds:
		if seconds, err := strconv.ParseFloat(*text, 64); err == nil && seconds > 0 {
			return start.Add(time.Duration(seconds * float64(time.Second)))
		}
	}
	return start
}

func bars(ctx context.Context, userID int64, source string, l lane, from, to time.Time) (Deltas, error) {
	rows, truncated, err := storedRows(ctx, userID, source, l, from, to)
	if err != nil {
		return Deltas{}, err
	}
	d := Deltas{Lane: l.of(source), Bars: [][3]float64{}, Truncated: truncated}
	for _, row := range rows {
		if row.Value == nil {
			continue
		}
		amount, err := strconv.ParseFloat(strings.TrimSpace(*row.Value), 64)
		if err != nil {
			continue
		}
		d.Bars = append(d.Bars, [3]float64{
			row.RecordedAt.Sub(from).Seconds(), l.ended(row.RecordedAt, row.Ends).Sub(from).Seconds(), amount,
		})
	}
	return d, nil
}

func spans(ctx context.Context, userID int64, source string, l lane, from, to time.Time) (Spans, error) {
	rows, truncated, err := storedRows(ctx, userID, source, l, from.AddDate(0, 0, -1), to)
	if err != nil {
		return Spans{}, err
	}
	s := Spans{Lane: l.of(source), Spans: []Span{}, Truncated: truncated}
	for _, row := range rows {
		end := l.ended(row.RecordedAt, row.Ends)
		if row.RecordedAt.Before(from) && !end.After(from) {
			continue
		}
		label := ""
		if row.Value != nil {
			label = *row.Value
		}
		s.Spans = append(s.Spans, Span{
			Start: row.RecordedAt.Sub(from).Seconds(), End: end.Sub(from).Seconds(), Label: label,
		})
	}
	return s, nil
}

// neighbours are the nearest dates before and after the day with records.
func neighbours(ctx context.Context, userID int64, kinds []Kind, from, to time.Time, loc *time.Location) (earlier, later *string, err error) {
	list, err := names(kinds)
	if err != nil {
		return nil, nil, err
	}
	near, err := db.SelectOne[struct {
		Before *time.Time
		After  *time.Time
	}](ctx, `
		select max(b.at) as before, min(a.at) as after
		from jsonb_to_recordset(?::jsonb) as k(source text, kind text),
		lateral (
			select max(recorded_at) as at from raw_records r
			where r.user_id = ? and r.source = k.source and r.kind = k.kind and r.recorded_at < ?
		) b,
		lateral (
			select min(recorded_at) as at from raw_records r
			where r.user_id = ? and r.source = k.source and r.kind = k.kind and r.recorded_at >= ?
		) a`, list, userID, from, userID, to)
	if err != nil {
		return nil, nil, err
	}
	date := func(at *time.Time) *string {
		if at == nil {
			return nil
		}
		d := at.In(loc).Format(time.DateOnly)
		return &d
	}
	return date(near.Before), date(near.After), nil
}

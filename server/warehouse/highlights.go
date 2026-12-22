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
	// highlightDays is how many days a highlight draws, its latest last.
	highlightDays = 14
	// averageDays is how many days before its latest a highlight averages.
	averageDays = 7
	// dailyReach is how many of a daily kind's latest rows are searched for
	// one that holds its value.
	dailyReach = 400
)

// Highlight is a measurement's latest day: its value that day, the values of
// the days up to it, and the average of the days before it.
type Highlight struct {
	Lane
	// Date is the latest day with a value; Recent is the values of the
	// highlightDays days ending on it, null where a day has none.
	Date   string     `json:"date"`
	Value  float64    `json:"value"`
	Recent []*float64 `json:"recent"`
	// Average is the mean of the values on the averageDays days before Date,
	// or null when none of them has one.
	Average *float64 `json:"average"`
	// Origin is the device or app the values are of, when the kind's rows
	// name several.
	Origin string `json:"origin"`
}

// Sleep is the latest night's sleep: the minutes its row says were slept,
// when it began and ended, and its stages.
type Sleep struct {
	Highlight
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Stages []Span    `json:"stages"`
}

// Highlights is what Home leads with: the latest sleep, and the latest day of
// steps, resting heart rate and heart rate variability.
type Highlights struct {
	Sleep   *Sleep      `json:"sleep"`
	Metrics []Highlight `json:"metrics"`
}

var (
	restingHeartRate = lane{kind: "health.daily_resting_heart_rate", label: "Resting HR", unit: "bpm",
		metric: "hr", value: "beats per minute"}
	heartRateVariability = lane{kind: "health.daily_heart_rate_variability", label: "HRV",
		unit: "ms", metric: "hrv", value: "average heart rate variability milliseconds"}
	dailySteps  = lane{kind: "fit.daily_activity_metrics", label: "Steps", metric: "steps", value: "Step count"}
	minuteSteps = lane{kind: "health.steps", label: "Steps", metric: "steps"}
	nightSleeps = lane{kind: "health.user_sleeps", label: "Sleep", unit: "min", metric: "sleep"}
)

// ReadHighlights reads the highlights from the kinds the person holds, with
// days in the timezone. Each reads a few weeks of one kind through the
// store's index by time.
func ReadHighlights(ctx context.Context, userID int64, kinds []Kind, loc *time.Location) (*Highlights, error) {
	out := &Highlights{Metrics: []Highlight{}}
	var steps *Highlight
	for _, k := range kinds {
		if k.Last == nil {
			continue
		}
		var err error
		switch k.Kind {
		case nightSleeps.kind:
			var sleep *Sleep
			if sleep, err = lastSleep(ctx, userID, kinds, k, loc); sleep != nil && (out.Sleep == nil || sleep.Date > out.Sleep.Date) {
				out.Sleep = sleep
			}
		case minuteSteps.kind:
			var h *Highlight
			if h, err = summedSteps(ctx, userID, k, loc); h != nil && (steps == nil || h.Date > steps.Date) {
				steps = h
			}
		case dailySteps.kind:
			var h *Highlight
			if h, err = dailyHighlight(ctx, userID, k, dailySteps); h != nil && (steps == nil || h.Date > steps.Date) {
				steps = h
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if steps != nil {
		out.Metrics = append(out.Metrics, *steps)
	}
	for _, l := range []lane{restingHeartRate, heartRateVariability} {
		for _, k := range kinds {
			if k.Kind != l.kind || k.Last == nil {
				continue
			}
			h, err := dailyHighlight(ctx, userID, k, l)
			if err != nil {
				return nil, err
			}
			if h != nil {
				out.Metrics = append(out.Metrics, *h)
			}
			break
		}
	}
	return out, nil
}

// highlight makes a highlight of the values of the days ending on date, or
// nil when the last has none.
func highlight(l Lane, date string, recent []*float64) *Highlight {
	last := recent[len(recent)-1]
	if last == nil {
		return nil
	}
	h := &Highlight{Lane: l, Date: date, Value: *last, Recent: recent}
	var sum float64
	var n int
	for _, v := range recent[max(0, len(recent)-1-averageDays) : len(recent)-1] {
		if v != nil {
			sum += *v
			n++
		}
	}
	if n > 0 {
		mean := sum / float64(n)
		h.Average = &mean
	}
	return h
}

// dailyHighlight is the highlight of a kind whose rows a source keeps one of
// a day, dated in UTC, ending at the latest row that holds the lane's value.
func dailyHighlight(ctx context.Context, userID int64, k Kind, l lane) (*Highlight, error) {
	rows, err := db.Select[struct{ RecordedAt time.Time }](ctx, `
		select recorded_at from (
			select recorded_at, deleted, payload ->> ?::text as value from raw_records
			where user_id = ? and source = ? and kind = ? and recorded_at <= ?
			order by recorded_at desc limit ?
		) r where not deleted and btrim(coalesce(value, '')) <> ''
		order by recorded_at desc limit 1`,
		l.value, userID, k.Source, k.Kind, *k.Last, dailyReach)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	last := rows[0].RecordedAt.UTC().Truncate(24 * time.Hour)
	recent, err := dailyValues(ctx, userID, k.Source, l, last.AddDate(0, 0, 1-highlightDays), highlightDays)
	if err != nil || recent == nil {
		return nil, err
	}
	return highlight(l.of(k.Source), last.Format(time.DateOnly), recent), nil
}

// days is the dates of the highlightDays days ending on the day of the
// moment in the timezone, with midnight of the first and of the day after
// the last.
func days(at time.Time, loc *time.Location) (dates []string, from, to time.Time) {
	at = at.In(loc)
	to = time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, loc)
	from = to.AddDate(0, 0, -highlightDays)
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format(time.DateOnly))
	}
	return dates, from, to
}

// summedSteps is the highlight of a kind of step counts over minutes: each
// day's sum, of the one device or app with the most steps on the latest day,
// since several count the same steps.
func summedSteps(ctx context.Context, userID int64, k Kind, loc *time.Location) (*Highlight, error) {
	dates, from, to := days(*k.Last, loc)
	// Postgres is given each day's bounds, since it may not know the timezone's name.
	type bound struct {
		Day  string    `json:"day"`
		From time.Time `json:"from"`
		To   time.Time `json:"to"`
	}
	bounds := make([]bound, len(dates))
	for i, d := range dates {
		bounds[i] = bound{d, from.AddDate(0, 0, i), from.AddDate(0, 0, i+1)}
	}
	encoded, err := json.Marshal(bounds)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[struct {
		Day    string
		Origin string
		Steps  float64
	}](ctx, `
		select d.day, coalesce(r.payload ->> 'data source', '') as origin,
			sum((r.payload ->> 'steps')::numeric)::float8 as steps
		from jsonb_to_recordset(?::jsonb) as d(day text, "from" timestamptz, "to" timestamptz), `+current+`
			and r.recorded_at >= d."from" and r.recorded_at < d."to"
			and r.payload ->> 'steps' ~ '^\s*\d+(\.\d+)?\s*$'
		group by 1, 2 order by 1, 2`,
		string(encoded), userID, k.Source, k.Kind, from, to)
	if err != nil {
		return nil, err
	}
	last := dates[len(dates)-1]
	origin, most := "", -1.0
	for _, row := range rows {
		if row.Day == last && row.Steps > most {
			origin, most = row.Origin, row.Steps
		}
	}
	if most < 0 {
		return nil, nil
	}
	recent := make([]*float64, len(dates))
	for _, row := range rows {
		if row.Origin != origin {
			continue
		}
		for i, d := range dates {
			if d == row.Day {
				recent[i] = &row.Steps
			}
		}
	}
	h := highlight(minuteSteps.of(k.Source), last, recent)
	h.Origin = origin
	return h, nil
}

// lastSleep is the highlight of sleeps: the minutes asleep of each night's
// sleep, a night being the day the sleep ended on in the timezone. Of a
// night's several sleeps it takes one with stages over one without, then the
// longest.
func lastSleep(ctx context.Context, userID int64, kinds []Kind, k Kind, loc *time.Location) (*Sleep, error) {
	rows, err := db.Select[struct {
		RecordedAt time.Time
		ID         *string
		Ends       *string
		Asleep     *string
		Type       *string
	}](ctx, `
		select r.recorded_at, r.payload ->> 'sleep_id' as id, r.payload ->> 'sleep_end' as ends,
			r.payload ->> 'minutes_asleep' as asleep, r.payload ->> 'sleep_type' as type
		from `+current+`
		order by r.recorded_at, r.external_id`,
		userID, k.Source, k.Kind, k.Last.AddDate(0, 0, -highlightDays-2), k.Last.Add(time.Second))
	if err != nil {
		return nil, err
	}
	type night struct {
		id         string
		start, end time.Time
		minutes    float64
		staged     bool
	}
	nights := map[string]night{}
	latest := ""
	for _, row := range rows {
		if row.Ends == nil || row.Asleep == nil {
			continue
		}
		end, err := time.Parse(time.RFC3339, *row.Ends)
		if err != nil {
			continue
		}
		minutes, err := strconv.ParseFloat(strings.TrimSpace(*row.Asleep), 64)
		if err != nil {
			continue
		}
		n := night{start: row.RecordedAt, end: end, minutes: minutes, staged: row.Type != nil && *row.Type == "STAGES"}
		if row.ID != nil {
			n.id = *row.ID
		}
		date := end.In(loc).Format(time.DateOnly)
		if had, ok := nights[date]; ok && (had.staged && !n.staged || had.staged == n.staged && had.minutes >= n.minutes) {
			continue
		}
		nights[date] = n
		if date > latest {
			latest = date
		}
	}
	if latest == "" {
		return nil, nil
	}
	end, err := StartOfDay(latest, loc)
	if err != nil {
		return nil, err
	}
	recent := make([]*float64, highlightDays)
	for i := range recent {
		if n, ok := nights[end.AddDate(0, 0, i+1-highlightDays).Format(time.DateOnly)]; ok {
			recent[i] = &n.minutes
		}
	}
	last := nights[latest]
	sleep := &Sleep{
		Highlight: *highlight(nightSleeps.of(k.Source), latest, recent),
		Start:     last.start, End: last.end, Stages: []Span{},
	}
	for _, s := range kinds {
		if s.Source != k.Source || s.Kind != "health.user_sleep_stages" || last.id == "" {
			continue
		}
		stages, err := db.Select[struct {
			RecordedAt time.Time
			Ends       *string
			Type       *string
		}](ctx, `
			select r.recorded_at, r.payload ->> 'sleep_stage_end' as ends, r.payload ->> 'sleep_stage_type' as type
			from `+current+` and r.payload ->> 'sleep_id' = ?
			order by r.recorded_at, r.external_id limit ?`,
			userID, s.Source, s.Kind, last.start, last.end.Add(time.Second), last.id, laneLimit)
		if err != nil {
			return nil, err
		}
		for _, stage := range stages {
			if stage.Ends == nil || stage.Type == nil {
				continue
			}
			end, err := time.Parse(time.RFC3339, *stage.Ends)
			if err != nil {
				continue
			}
			sleep.Stages = append(sleep.Stages, Span{
				Start: stage.RecordedAt.Sub(last.start).Seconds(), End: end.Sub(last.start).Seconds(), Label: *stage.Type,
			})
		}
	}
	return sleep, nil
}

package warehouse

import (
	"context"
	"strings"
	"time"

	"app/measures"
)

const (
	// highlightDays is how many days a highlight draws, its latest last.
	highlightDays = 14
	// averageDays is how many days before its latest a highlight averages.
	averageDays = 7
)

// Lane names a measure that is drawn, and the kind its latest day is read from.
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
	// Origin is the device or app the latest day's value is of.
	Origin string `json:"origin"`
}

// Sleep is the latest night's sleep: the minutes its source says were slept,
// when it began and ended, and its stages.
type Sleep struct {
	Highlight
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Stages []Span    `json:"stages"`
}

// Highlights is what Home leads with: the latest sleep, and the latest day of
// steps, resting heart rate and heart rate variability, of any source.
type Highlights struct {
	Sleep   *Sleep      `json:"sleep"`
	Metrics []Highlight `json:"metrics"`
}

// ReadHighlights reads the highlights, with days in the timezone.
func ReadHighlights(ctx context.Context, userID int64, loc *time.Location) (*Highlights, error) {
	out := &Highlights{Metrics: []Highlight{}}
	var err error
	if out.Sleep, err = lastSleep(ctx, userID, loc); err != nil {
		return nil, err
	}
	for _, l := range []struct{ measure, label, unit, metric string }{
		{"steps", "Steps", "", "steps"},
		{"resting_heart_rate", "Resting HR", "bpm", "hr"},
		{"hrv", "HRV", "ms", "hrv"},
	} {
		m := measures.Find(l.measure)
		last, err := measures.Latest(ctx, userID, m, loc)
		if err != nil {
			return nil, err
		}
		if last == nil {
			continue
		}
		first := last.AddDate(0, 0, 1-highlightDays)
		days, err := measures.Daily(ctx, userID, m, first, *last, measures.Only{})
		if err != nil {
			return nil, err
		}
		if len(days) == 0 {
			continue
		}
		values := map[string]float64{}
		for _, day := range days {
			values[day.Date] = day.Totals[0].Value(m.Aggregate)
		}
		from := days[len(days)-1].Totals[0].From
		h := highlight(Lane{Source: from.Source, Kind: from.Kind, Label: l.label, Unit: l.unit, Metric: l.metric}, *last, values)
		h.Origin = originName(from.Origin)
		out.Metrics = append(out.Metrics, h)
	}
	return out, nil
}

// originName is a device or app by the name people know it by, where its
// source gives a code for one.
func originName(origin string) string {
	switch {
	case origin == "com.fitbit.FitbitMobile", origin == "FITBIT":
		return "Fitbit"
	case origin == "HEALTH_CONNECT":
		return "Health Connect"
	case origin == "com.strava":
		return "Strava"
	case origin == "com.google.android.apps.fitness":
		return "Google Fit"
	case strings.HasPrefix(origin, "com.android.healthconnect.phone"):
		return "Phone"
	}
	return origin
}

// highlight makes a highlight of the values of the days ending on the last.
func highlight(l Lane, last time.Time, values map[string]float64) Highlight {
	h := Highlight{Lane: l, Date: last.Format(time.DateOnly), Recent: make([]*float64, highlightDays)}
	h.Value = values[h.Date]
	var sum float64
	var n int
	for i := range h.Recent {
		v, ok := values[last.AddDate(0, 0, i+1-highlightDays).Format(time.DateOnly)]
		if !ok {
			continue
		}
		h.Recent[i] = &v
		if before := highlightDays - 1 - i; before > 0 && before <= averageDays {
			sum += v
			n++
		}
	}
	if n > 0 {
		mean := sum / float64(n)
		h.Average = &mean
	}
	return h
}

// lastSleep is the highlight of sleeps: the minutes asleep of each night's
// sleep, a night being the day the sleep ended on in the timezone.
func lastSleep(ctx context.Context, userID int64, loc *time.Location) (*Sleep, error) {
	newest, err := measures.Newest(ctx, userID, measures.Sleep, time.Now().AddDate(0, 0, 1), 1, nil)
	if err != nil || len(newest) == 0 {
		return nil, err
	}
	last := measures.Midnight(newest[0].End.In(loc))
	sleeps, err := measures.Sessions(ctx, userID, measures.Sleep, last.AddDate(0, 0, 1-highlightDays), measures.NextDay(last))
	if err != nil {
		return nil, err
	}
	nights := measures.Nights(sleeps, loc)
	date := last.Format(time.DateOnly)
	night, ok := nights[date]
	if !ok {
		return nil, nil
	}
	values := map[string]float64{}
	for day, n := range nights {
		values[day] = n.Asleep()
	}
	stages, err := measures.Stages(ctx, userID, night.Session)
	if err != nil {
		return nil, err
	}
	sleep := &Sleep{
		Highlight: highlight(Lane{Source: night.Source, Kind: night.Kind, Label: "Sleep", Unit: "min", Metric: "sleep"}, last, values),
		Start:     night.Start.UTC(), End: night.End.UTC(), Stages: []Span{},
	}
	for _, s := range stages {
		sleep.Stages = append(sleep.Stages, Span{
			Start: s.Start.Sub(night.Start).Seconds(), End: s.End.Sub(night.Start).Seconds(), Label: s.Stage,
		})
	}
	return sleep, nil
}

package mcpserver

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"app/activities"
	"app/measures"
)

const (
	// mostSummaryDays is the most days a summary reads.
	mostSummaryDays = 400
	// fewDays is how long a range may be for its sleeps to be listed.
	fewDays = 7
	// fewWorkouts is how many workouts a summary lists.
	fewWorkouts = 12
)

type summaryInput struct {
	From        string `json:"from" jsonschema:"the day, or the first day, such as 2026-11-14"`
	To          string `json:"to,omitempty" jsonschema:"the last day, included; the first when not given"`
	CompareFrom string `json:"compare_from,omitempty" jsonschema:"the first day of another range to summarise beside it"`
	CompareTo   string `json:"compare_to,omitempty" jsonschema:"the last day of the other range, included"`
	Timezone    string `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
}

type summaryOutput struct {
	Timezone string  `json:"timezone"`
	Period   period  `json:"period"`
	Compared *period `json:"compared,omitempty"`
	Note     string  `json:"note,omitempty"`
}

type period struct {
	From     string          `json:"from"`
	To       string          `json:"to"`
	Days     int             `json:"days"`
	Measures []periodMeasure `json:"measures" jsonschema:"the measures with values in the range; one that isn't here has none"`
	Sleep    *periodSleep    `json:"sleep,omitempty"`
	Workouts *periodWorkouts `json:"workouts,omitempty"`
}

type periodMeasure struct {
	Measure string   `json:"measure"`
	Unit    string   `json:"unit"`
	Total   *float64 `json:"total,omitempty" jsonschema:"the sum over the days, for what is counted"`
	Average *float64 `json:"average,omitempty" jsonschema:"the mean of the days' values"`
	Min     *float64 `json:"min,omitempty" jsonschema:"the lowest reading"`
	Max     *float64 `json:"max,omitempty" jsonschema:"the highest reading"`
	Days    int      `json:"days_with_values"`
	From    []string `json:"read_from" jsonschema:"the source, kind and origin the days were read from, most days first"`
	Note    string   `json:"note,omitempty"`

	kinds []string
}

type periodSleep struct {
	Nights        int                `json:"nights"`
	AverageAsleep float64            `json:"average_asleep_min"`
	AverageStages map[string]float64 `json:"average_stage_min,omitempty"`
	Sleeps        []sleepItem        `json:"sleeps,omitempty"`
}

type periodWorkouts struct {
	Count  int            `json:"count"`
	Sports []sportTotal   `json:"by_sport"`
	Listed []activityItem `json:"workouts" jsonschema:"the latest of them"`
}

type sportTotal struct {
	Sport    string  `json:"sport"`
	Count    int     `json:"count"`
	Minutes  float64 `json:"minutes"`
	Distance float64 `json:"distance_m,omitempty"`
}

func (t tools) summary(ctx context.Context, in summaryInput) (summaryOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return summaryOutput{}, err
	}
	out := summaryOutput{Timezone: loc.String()}
	if in.From == "" {
		return out, say("from is needed")
	}
	p, err := t.period(ctx, in.From, in.To, loc)
	if err != nil {
		return out, err
	}
	out.Period = *p
	if in.CompareFrom != "" {
		if out.Compared, err = t.period(ctx, in.CompareFrom, in.CompareTo, loc); err != nil {
			return out, err
		}
	} else if in.CompareTo != "" {
		return out, say("compare_from is needed with compare_to")
	}
	if out.Note, err = t.building(ctx); err != nil {
		return out, err
	}
	if differ := differing(out.Period, out.Compared); len(differ) > 0 {
		out.Note = strings.TrimSpace(out.Note + " The two ranges are read from different kinds of record for " + strings.Join(differ, ", ") + ". " + mixedMethods)
	}
	return out, nil
}

// differing is the measures two ranges read from different kinds.
func differing(a period, b *period) []string {
	var out []string
	if b == nil {
		return nil
	}
	for _, x := range a.Measures {
		for _, y := range b.Measures {
			if x.Measure == y.Measure && !slices.Equal(x.kinds, y.kinds) {
				out = append(out, x.Measure)
			}
		}
	}
	return out
}

func (t tools) period(ctx context.Context, fromText, toText string, loc *time.Location) (*period, error) {
	from, _, err := parseTime(fromText, loc)
	if err != nil {
		return nil, err
	}
	from = measures.Midnight(from)
	last := from
	if toText != "" {
		if last, _, err = parseTime(toText, loc); err != nil {
			return nil, err
		}
		last = measures.Midnight(last)
	}
	if last.Before(from) {
		return nil, say("the last day is before the first")
	}
	to := measures.NextDay(last)
	days := len(measures.Bounds(from, to, measures.NextDay)) - 1
	if days > mostSummaryDays {
		return nil, say("a summary is of at most %d days; aggregate by month reads longer ranges", mostSummaryDays)
	}
	p := &period{From: from.Format(time.DateOnly), To: last.Format(time.DateOnly), Days: days, Measures: []periodMeasure{}}
	for i := range measures.Map {
		m := &measures.Map[i]
		held, err := measures.Daily(ctx, t.userID, m, from, last, measures.Only{})
		if err != nil {
			return nil, err
		}
		if len(held) == 0 {
			continue
		}
		point, read := fold(m, held)
		row := periodMeasure{Measure: m.Name, Unit: m.Unit, Days: len(held), Min: point.Min, Max: point.Max}
		if m.Aggregate == measures.Sum {
			row.Total = &point.Value
			if len(held) > 1 {
				row.Average = point.PerDay
			}
		} else {
			row.Average = &point.Value
		}
		for _, r := range ranked(read) {
			row.From = append(row.From, r.Source+" "+r.Kind+": "+r.Origin)
		}
		if row.kinds = kindsRead(read); len(row.kinds) > 1 {
			row.Note = "Its days are read from different kinds of record. " + mixedMethods
			for i, r := range ranked(read) {
				row.From[i] += fmt.Sprintf(" (days: %d)", r.Days)
			}
		}
		p.Measures = append(p.Measures, row)
	}

	sleeps, err := t.sleeps(ctx, from, to)
	if err != nil {
		return nil, err
	}
	if len(sleeps) > 0 {
		nights := measures.Nights(sleeps, loc)
		s := &periodSleep{Nights: len(nights)}
		stages, staged := map[string]float64{}, 0.0
		for _, n := range nights {
			s.AverageAsleep += n.Asleep() / float64(len(nights))
			if n.Staged() {
				staged++
				for stage, minutes := range n.StageMinutes {
					stages[stage] += minutes
				}
			}
		}
		s.AverageAsleep = round(s.AverageAsleep)
		for stage, minutes := range stages {
			stages[stage] = round(minutes / staged)
		}
		s.AverageStages = stages
		if days <= fewDays {
			s.Sleeps = sleepItems(sleeps, nights, loc)
		}
		p.Sleep = s
	}

	workouts, err := t.workouts(ctx, from, to)
	if err != nil || len(workouts) == 0 {
		return p, err
	}
	w := &periodWorkouts{Count: len(workouts)}
	for _, o := range workouts {
		name := measures.SportName(o.Sport)
		i := slices.IndexFunc(w.Sports, func(s sportTotal) bool { return s.Sport == name })
		if i < 0 {
			i = len(w.Sports)
			w.Sports = append(w.Sports, sportTotal{Sport: name})
		}
		w.Sports[i].Count++
		w.Sports[i].Minutes += moving(o.Session) / 60
		if o.DistanceMeters != nil {
			w.Sports[i].Distance += *o.DistanceMeters
		}
	}
	for i := range w.Sports {
		w.Sports[i].Minutes, w.Sports[i].Distance = round(w.Sports[i].Minutes), round(w.Sports[i].Distance)
	}
	slices.SortStableFunc(w.Sports, func(a, b sportTotal) int { return b.Count - a.Count })
	w.Listed, err = t.activityItems(ctx, workouts[:min(fewWorkouts, len(workouts))], loc)
	p.Workouts = w
	return p, err
}

// sleeps is the sleeps that ended in a range.
func (t tools) sleeps(ctx context.Context, from, to time.Time) ([]measures.Occasion, error) {
	all, err := measures.Sessions(ctx, t.userID, measures.Sleep, from, to)
	return slices.DeleteFunc(all, func(o measures.Occasion) bool { return o.End.Before(from) || !o.End.Before(to) }), err
}

// workouts is the workouts that began in a range.
func (t tools) workouts(ctx context.Context, from, to time.Time) ([]measures.Occasion, error) {
	all, err := measures.Sessions(ctx, t.userID, measures.Workout, from, to)
	return slices.DeleteFunc(all, func(o measures.Occasion) bool { return o.Start.Before(from) || !o.Start.Before(to) }), err
}

// moving is the seconds a workout took, without its pauses when its source
// says.
func moving(s measures.Session) float64 {
	if s.MovingSeconds != nil {
		return *s.MovingSeconds
	}
	return s.End.Sub(s.Start).Seconds()
}

func (t tools) activityItems(ctx context.Context, list []measures.Occasion, loc *time.Location) ([]activityItem, error) {
	sessions := make([]measures.Session, len(list))
	for i, o := range list {
		sessions[i] = o.Session
	}
	names, err := activities.Names(ctx, t.userID, sessions)
	if err != nil {
		return nil, err
	}
	out := make([]activityItem, len(list))
	for i, o := range list {
		out[i] = activityOf(o, names[i], loc)
	}
	return out, nil
}

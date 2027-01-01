package mcpserver

import (
	"context"
	"slices"
	"strings"
	"time"

	"app/measures"
)

type sleepInput struct {
	From     string `json:"from,omitempty" jsonschema:"first wake-up day, such as 2026-11-01"`
	To       string `json:"to,omitempty" jsonschema:"last wake-up day, included; or the next of the page before"`
	Source   string `json:"source,omitempty" jsonschema:"only sleeps this source recorded"`
	Limit    int    `json:"limit,omitempty" jsonschema:"most sleeps to list, 1 to 100; 31 when not given"`
	Timezone string `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
}

type sleepOutput struct {
	Timezone string      `json:"timezone"`
	Sleeps   []sleepItem `json:"sleeps"`
	Next     string      `json:"next,omitempty" jsonschema:"there are older ones; give this as to"`
	Notes    []string    `json:"notes,omitempty"`
}

type sleepItem struct {
	RecordID int64              `json:"record_id"`
	Date     string             `json:"date" jsonschema:"the day the person woke up"`
	Start    string             `json:"start"`
	End      string             `json:"end"`
	Asleep   *float64           `json:"asleep_min,omitempty"`
	Stages   map[string]float64 `json:"stage_min,omitempty"`
	Nap      bool               `json:"nap,omitempty" jsonschema:"another sleep that day was the night's"`
	Source   string             `json:"source"`
	Origin   string             `json:"origin,omitempty"`
	Copies   []copyItem         `json:"copies,omitempty" jsonschema:"other sources' records of the same"`
}

type copyItem struct {
	RecordID  int64    `json:"record_id"`
	Source    string   `json:"source"`
	Origin    string   `json:"origin,omitempty"`
	Asleep    *float64 `json:"asleep_min,omitempty"`
	Distance  *float64 `json:"distance_m,omitempty"`
	HeartRate *float64 `json:"avg_heart_rate,omitempty"`
	Energy    *float64 `json:"energy_kcal,omitempty"`
	Steps     *float64 `json:"steps,omitempty"`
}

func copyItems(copies []measures.Session) []copyItem {
	var out []copyItem
	for _, c := range copies {
		out = append(out, copyItem{RecordID: c.RecordID, Source: c.Source, Origin: c.Origin,
			Asleep: rounded(c.AsleepMinutes), Distance: rounded(c.DistanceMeters), HeartRate: rounded(c.AvgHeartRate),
			Energy: rounded(c.EnergyKcal), Steps: rounded(c.Steps)})
	}
	return out
}

func sleepItems(sleeps []measures.Occasion, nights map[string]measures.Occasion, loc *time.Location) []sleepItem {
	out := make([]sleepItem, 0, len(sleeps))
	for _, o := range sleeps {
		out = append(out, sleepItemOf(o, isNap(o.Session, nights, loc), loc))
	}
	return out
}

func sleepItemOf(o measures.Occasion, nap bool, loc *time.Location) sleepItem {
	item := sleepItem{RecordID: o.RecordID, Date: o.End.In(loc).Format(time.DateOnly), Start: clock(o.Start, loc), End: clock(o.End, loc),
		Asleep: rounded(o.AsleepMinutes), Nap: nap, Source: o.Source, Origin: o.Origin, Copies: copyItems(o.Copies)}
	if len(o.StageMinutes) > 0 {
		item.Stages = map[string]float64{}
		for stage, minutes := range o.StageMinutes {
			item.Stages[stage] = round(minutes)
		}
	}
	return item
}

// isNap says whether another sleep was the night of the day a sleep ended on.
// The sleep is its occasion's preferred record, as nights hold only those.
func isNap(s measures.Session, nights map[string]measures.Occasion, loc *time.Location) bool {
	return nights[s.End.In(loc).Format(time.DateOnly)].RecordID != s.RecordID
}

// recordedBy says whether a source and origin recorded the sleep or workout,
// first or as a copy.
func recordedBy(o measures.Occasion, source, origin string) bool {
	return slices.ContainsFunc(append([]measures.Session{o.Session}, o.Copies...), func(s measures.Session) bool {
		return (source == "" || s.Source == source) && (origin == "" || s.Origin == origin)
	})
}

// sessionRange is a list's range, open ends being all there is.
func sessionRange(from, to string, loc *time.Location) (time.Time, time.Time, error) {
	start, end, err := parseRange(from, to, loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if start == nil {
		start = new(time.Unix(0, 0))
	}
	if end == nil {
		end = new(time.Now().AddDate(0, 0, 1))
	}
	return *start, *end, nil
}

func (t tools) listSleep(ctx context.Context, in sleepInput) (sleepOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return sleepOutput{}, err
	}
	out := sleepOutput{Timezone: loc.String(), Sleeps: []sleepItem{}}
	limit, err := limitOf(in.Limit, 31, 100)
	if err != nil {
		return out, err
	}
	from, to, err := sessionRange(in.From, in.To, loc)
	if err != nil {
		return out, err
	}
	// Which sleep is a day's night takes the whole day, and a page may end
	// partway through one.
	lastDay := measures.Midnight(to.Add(-time.Nanosecond).In(loc))
	all, err := t.sleeps(ctx, measures.Midnight(from.In(loc)), measures.NextDay(lastDay))
	if err != nil {
		return out, err
	}
	nights := measures.Nights(all, loc)
	kept := slices.DeleteFunc(all, func(o measures.Occasion) bool {
		return o.End.Before(from) || !o.End.Before(to) || !recordedBy(o, in.Source, "")
	})
	if len(kept) > limit {
		kept = kept[:limit]
		out.Next = kept[limit-1].End.UTC().Format(time.RFC3339Nano)
	}
	out.Sleeps = sleepItems(kept, nights, loc)
	if len(kept) == 0 {
		out.Notes, err = t.noneOf(ctx, measures.Sleep, in.Source, "", loc)
	}
	return out, err
}

// noneOf says what there is when a list is empty, or that a name it was
// narrowed by isn't one.
func (t tools) noneOf(ctx context.Context, sessionType, source, origin string, loc *time.Location) ([]string, error) {
	all, err := measures.Sessions(ctx, t.userID, sessionType, time.Unix(0, 0), time.Now().AddDate(0, 0, 2))
	if err != nil {
		return nil, err
	}
	what := map[string]string{measures.Sleep: "sleeps", measures.Workout: "workouts"}[sessionType]
	note, err := t.building(ctx)
	if err != nil {
		return nil, err
	}
	var notes []string
	if note != "" {
		notes = append(notes, note)
	}
	if len(all) == 0 {
		return append(notes, "The warehouse holds no "+what+"."), nil
	}
	var sources, origins []string
	var found bool
	for _, o := range all {
		found = found || recordedBy(o, source, origin)
		for _, s := range append([]measures.Session{o.Session}, o.Copies...) {
			sources = appendNew(sources, s.Source)
			if s.Origin != "" {
				origins = appendNew(origins, s.Origin)
			}
		}
	}
	if !found {
		if source != "" && !slices.Contains(sources, source) {
			return nil, say("no %s from a source %q; they're from %s", what, source, strings.Join(sources, ", "))
		}
		return nil, say("no %s from an origin %q; their origins are %s", what, origin, strings.Join(origins, ", "))
	}
	return append(notes, "None in that range; "+what+" run from "+all[len(all)-1].End.In(loc).Format(time.DateOnly)+" to "+all[0].End.In(loc).Format(time.DateOnly)+"."), nil
}

type activitiesInput struct {
	From     string `json:"from,omitempty" jsonschema:"first day, such as 2026-11-01"`
	To       string `json:"to,omitempty" jsonschema:"last day, included; or the next of the page before"`
	Sport    string `json:"sport,omitempty" jsonschema:"only this sport, such as run, walk, hike or ride, or another as overview names them"`
	Source   string `json:"source,omitempty" jsonschema:"only those this source recorded"`
	Origin   string `json:"origin,omitempty" jsonschema:"only those this device or app recorded"`
	Limit    int    `json:"limit,omitempty" jsonschema:"most to list, 1 to 100; 20 when not given"`
	Timezone string `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
}

type activitiesOutput struct {
	Timezone   string         `json:"timezone"`
	Activities []activityItem `json:"activities"`
	Next       string         `json:"next,omitempty" jsonschema:"there are older ones; give this as to"`
	Notes      []string       `json:"notes,omitempty"`
}

type activityItem struct {
	RecordID     int64      `json:"record_id"`
	Name         string     `json:"name"`
	Sport        string     `json:"sport"`
	Start        string     `json:"start"`
	End          string     `json:"end"`
	Distance     *float64   `json:"distance_m,omitempty"`
	MovingSecs   *float64   `json:"moving_s,omitempty" jsonschema:"without pauses, when the source says"`
	Pace         string     `json:"pace_per_km,omitempty" jsonschema:"minutes and seconds for a kilometre, over the moving time when it's known"`
	Speed        *float64   `json:"speed_kmh,omitempty"`
	AvgHeartRate *float64   `json:"avg_heart_rate,omitempty"`
	MaxHeartRate *float64   `json:"max_heart_rate,omitempty"`
	Ascent       *float64   `json:"ascent_m,omitempty"`
	Energy       *float64   `json:"energy_kcal,omitempty"`
	Steps        *float64   `json:"steps,omitempty"`
	Source       string     `json:"source"`
	Origin       string     `json:"origin,omitempty"`
	Copies       []copyItem `json:"copies,omitempty" jsonschema:"other records of the same workout"`
}

func activityOf(o measures.Occasion, name string, loc *time.Location) activityItem {
	item := activityItem{RecordID: o.RecordID, Name: name, Sport: measures.SportName(o.Sport), Start: clock(o.Start, loc), End: clock(o.End, loc),
		Distance: rounded(o.DistanceMeters), MovingSecs: rounded(o.MovingSeconds), AvgHeartRate: rounded(o.AvgHeartRate),
		MaxHeartRate: rounded(o.MaxHeartRate), Ascent: rounded(o.AscentMeters), Energy: rounded(o.EnergyKcal), Steps: rounded(o.Steps),
		Source: o.Source, Origin: o.Origin, Copies: copyItems(o.Copies)}
	if seconds := moving(o.Session); o.DistanceMeters != nil && *o.DistanceMeters >= 100 && seconds > 0 {
		switch item.Sport {
		case "run", "walk", "hike":
			item.Pace = time.Time{}.Add(time.Duration(seconds / *o.DistanceMeters * 1000 * float64(time.Second))).Format("4:05")
			if seconds / *o.DistanceMeters >= 3.6 {
				item.Pace = ""
			}
		default:
			item.Speed = new(round(*o.DistanceMeters / seconds * 3.6))
		}
	}
	return item
}

// ofSport is the workouts of a sport, by its own name or a copy's.
func (t tools) ofSport(ctx context.Context, list []measures.Occasion, sport string) ([]measures.Occasion, error) {
	want := measures.SportName(sport)
	is := func(o measures.Occasion) bool {
		return slices.ContainsFunc(append([]measures.Session{o.Session}, o.Copies...), func(s measures.Session) bool {
			return measures.SportName(s.Sport) == want
		})
	}
	kept := slices.DeleteFunc(slices.Clone(list), func(o measures.Occasion) bool { return !is(o) })
	if len(kept) > 0 {
		return kept, nil
	}
	all, err := measures.Sessions(ctx, t.userID, measures.Workout, time.Unix(0, 0), time.Now().AddDate(0, 0, 2))
	if err != nil || len(all) == 0 || slices.ContainsFunc(all, is) {
		return kept, err
	}
	var held []string
	for _, o := range all {
		held = appendNew(held, measures.SportName(o.Sport))
	}
	slices.Sort(held)
	return nil, say("no workouts of a sport %q; the sports are %s", sport, strings.Join(held, ", "))
}

func (t tools) listActivities(ctx context.Context, in activitiesInput) (activitiesOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return activitiesOutput{}, err
	}
	out := activitiesOutput{Timezone: loc.String(), Activities: []activityItem{}}
	limit, err := limitOf(in.Limit, 20, 100)
	if err != nil {
		return out, err
	}
	from, to, err := sessionRange(in.From, in.To, loc)
	if err != nil {
		return out, err
	}
	kept, err := t.workouts(ctx, from, to)
	if err != nil {
		return out, err
	}
	if in.Sport != "" {
		if kept, err = t.ofSport(ctx, kept, in.Sport); err != nil {
			return out, err
		}
	}
	kept = slices.DeleteFunc(kept, func(o measures.Occasion) bool { return !recordedBy(o, in.Source, in.Origin) })
	if len(kept) > limit {
		kept = kept[:limit]
		out.Next = kept[limit-1].Start.UTC().Format(time.RFC3339Nano)
	}
	if out.Activities, err = t.activityItems(ctx, kept, loc); err != nil {
		return out, err
	}
	if len(kept) == 0 {
		out.Notes, err = t.noneOf(ctx, measures.Workout, in.Source, in.Origin, loc)
	}
	return out, err
}

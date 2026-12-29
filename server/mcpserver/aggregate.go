package mcpserver

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"app/measures"
	"app/warehouse"
)

// mostPoints is the most stretches of time one aggregate gives.
const mostPoints = 400

type aggregateInput struct {
	Measure  string `json:"measure,omitempty" jsonschema:"a measure as overview names it, sleep (minutes asleep, by wake-up day) or workouts (how many)"`
	Source   string `json:"source,omitempty" jsonschema:"with measure, only this source; with kind, the kind's source"`
	Kind     string `json:"kind,omitempty" jsonschema:"a raw kind, in place of measure"`
	Path     string `json:"path,omitempty" jsonschema:"with kind, the number to aggregate: a field, or a path as describe_kind gives it; without it records are counted"`
	Bucket   string `json:"bucket,omitempty" jsonschema:"minute, 15min, hour, day, week (from Monday) or month; day when not given"`
	From     string `json:"from,omitempty" jsonschema:"first day such as 2026-11-01, or a time such as 2026-11-01T07:30; when not given, some buckets before the last"`
	To       string `json:"to,omitempty" jsonschema:"last day, included, or a time, not included; the latest value when not given"`
	Timezone string `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
	Origin   string `json:"origin,omitempty" jsonschema:"only this device or app, as overview names it"`
	GroupBy  string `json:"group_by,omitempty" jsonschema:"source or origin: one series each, side by side"`
	Sport    string `json:"sport,omitempty" jsonschema:"with the workouts measure, only this sport"`
}

func (in aggregateInput) ranged() bool { return in.From != "" }

type aggregateOutput struct {
	Measure  string     `json:"measure,omitempty"`
	Unit     string     `json:"unit,omitempty"`
	Value    string     `json:"value" jsonschema:"what each point's value is"`
	Bucket   string     `json:"bucket"`
	Timezone string     `json:"timezone"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Points   []point    `json:"points" jsonschema:"the buckets with values, oldest first; one that isn't here has none"`
	Groups   []series   `json:"groups,omitempty" jsonschema:"with group_by, a series for each"`
	ReadFrom []readFrom `json:"read_from,omitempty" jsonschema:"the devices and apps the points were read from"`
	AlsoHeld []readFrom `json:"also_held,omitempty" jsonschema:"others that recorded the same in the range; not added"`
	Notes    []string   `json:"notes,omitempty"`
}

type readFrom struct {
	measures.From
	Days int `json:"days,omitempty"`
}

type series struct {
	Source string  `json:"source"`
	Origin string  `json:"origin,omitempty"`
	Points []point `json:"points"`
}

type point struct {
	Start string  `json:"start"`
	Value float64 `json:"value"`
	// PerDay and Days say how a longer bucket is made up.
	PerDay   *float64 `json:"per_day,omitempty" jsonschema:"the mean of its days that have values"`
	Days     int      `json:"days,omitempty" jsonschema:"how many of its days have values"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Sum      *float64 `json:"sum,omitempty"`
	Count    int64    `json:"count,omitempty"`
	Distance *float64 `json:"distance_m,omitempty"`
	Minutes  *float64 `json:"minutes,omitempty"`
	ReadFrom []string `json:"read_from,omitempty" jsonschema:"the source and kind it was read from, when some are days' own figures and others averages of readings"`
}

type bucket struct {
	next func(time.Time) time.Time
	// back is how many a range without a start holds.
	back  int
	short bool
}

func every(d time.Duration, back int) bucket {
	return bucket{func(at time.Time) time.Time { return at.Add(d) }, back, true}
}

var buckets = map[string]bucket{
	"minute": every(time.Minute, 60),
	"15min":  every(15*time.Minute, 96),
	"hour":   every(time.Hour, 24),
	"day":    {measures.NextDay, 30, false},
	"week":   {func(at time.Time) time.Time { return at.AddDate(0, 0, 7) }, 12, false},
	"month":  {func(at time.Time) time.Time { return at.AddDate(0, 1, 0) }, 12, false},
}

// startOf is the start of the bucket a moment is in.
func startOf(name string, at time.Time) time.Time {
	day := measures.Midnight(at)
	switch name {
	case "minute":
		return at.Truncate(time.Minute)
	case "15min":
		return at.Truncate(15 * time.Minute)
	case "hour":
		return time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), 0, 0, 0, at.Location())
	case "week":
		return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	case "month":
		return day.AddDate(0, 0, 1-day.Day())
	}
	return day
}

func (t tools) aggregate(ctx context.Context, in aggregateInput) (aggregateOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return aggregateOutput{}, err
	}
	in.Bucket = cmp.Or(in.Bucket, "day")
	b, ok := buckets[in.Bucket]
	if !ok {
		return aggregateOutput{}, say("unknown bucket %q; it's one of minute, 15min, hour, day, week and month", in.Bucket)
	}
	if in.GroupBy != "" && in.GroupBy != "source" && in.GroupBy != "origin" {
		return aggregateOutput{}, say("unknown group_by %q; it's source or origin", in.GroupBy)
	}
	switch {
	case in.Measure != "" && in.Kind != "":
		return aggregateOutput{}, say("give measure, or source and kind, not both")
	case in.Kind != "":
		return t.aggregateKind(ctx, in, b, loc)
	case in.Path != "":
		return aggregateOutput{}, say("path needs source and kind")
	case in.Measure == "":
		return aggregateOutput{}, say("give a measure (%s), or a source and kind", strings.Join(measureNames(), ", "))
	}
	if in.Sport != "" && in.Measure != "workouts" {
		return aggregateOutput{}, say("sport is only for the workouts measure")
	}
	var out aggregateOutput
	if in.Measure == "sleep" || in.Measure == "workouts" {
		out, err = t.aggregateSessions(ctx, in, b, loc)
	} else if m := measures.Find(in.Measure); m != nil {
		out, err = t.aggregateMeasure(ctx, in, m, b, loc)
	} else {
		return out, say("no measure %q; the measures are %s", in.Measure, strings.Join(measureNames(), ", "))
	}
	if err != nil {
		return out, err
	}
	if note, err := t.building(ctx); err != nil {
		return out, err
	} else if note != "" {
		out.Notes = append(out.Notes, note)
	}
	return out, nil
}

func measureNames() []string {
	var out []string
	for _, m := range measures.Map {
		out = append(out, m.Name)
	}
	return append(out, "sleep", "workouts")
}

// spanOf is the bounds of an aggregate's buckets. Without an end it goes to
// the latest value's day, and a start is moved back to that of its bucket.
func spanOf(in aggregateInput, b bucket, latest time.Time, loc *time.Location) ([]time.Time, error) {
	from, to, err := parseRange(in.From, in.To, loc)
	if err != nil {
		return nil, err
	}
	if to == nil {
		end := measures.NextDay(measures.Midnight(latest.In(loc)))
		if from != nil && !end.After(*from) {
			end = measures.NextDay(measures.Midnight(*from))
		}
		to = &end
	}
	if from == nil {
		start := startOf(in.Bucket, to.Add(-time.Nanosecond))
		for range b.back - 1 {
			switch in.Bucket {
			case "month":
				start = start.AddDate(0, -1, 0)
			case "week":
				start = start.AddDate(0, 0, -7)
			case "day":
				start = start.AddDate(0, 0, -1)
			default:
				start = start.Add(-b.next(time.Time{}).Sub(time.Time{}))
			}
		}
		from = &start
	}
	bounds := []time.Time{}
	for at := startOf(in.Bucket, *from); at.Before(*to); at = b.next(at) {
		if len(bounds) == mostPoints {
			return nil, say("that range has more than %d buckets; ask for a shorter one or a longer bucket", mostPoints)
		}
		bounds = append(bounds, at)
	}
	return append(bounds, *to), nil
}

func newAggregate(in aggregateInput, bounds []time.Time, loc *time.Location) aggregateOutput {
	return aggregateOutput{
		Measure: in.Measure, Bucket: in.Bucket, Timezone: loc.String(), Points: []point{},
		From: clock(bounds[0], loc), To: clock(bounds[len(bounds)-1], loc),
	}
}

func startText(at time.Time, b bucket) string {
	if b.short {
		return at.Format("2006-01-02T15:04-07:00")
	}
	return at.Format(time.DateOnly)
}

func (t tools) aggregateMeasure(ctx context.Context, in aggregateInput, m *measures.Measure, b bucket, loc *time.Location) (aggregateOutput, error) {
	origins, err := measures.Origins(ctx, t.userID, m)
	if err != nil {
		return aggregateOutput{}, err
	}
	if len(origins) == 0 {
		note, err := t.building(ctx)
		if err != nil {
			return aggregateOutput{}, err
		}
		return aggregateOutput{}, say("the warehouse holds no %s. %s", m.Name, note)
	}
	if err := known(in, m.Name, origins); err != nil {
		return aggregateOutput{}, err
	}
	latest, err := measures.Latest(ctx, t.userID, m, loc)
	if err != nil {
		return aggregateOutput{}, err
	}
	bounds, err := spanOf(in, b, *latest, loc)
	if err != nil {
		return aggregateOutput{}, err
	}
	out := newAggregate(in, bounds, loc)
	out.Unit, out.Value = m.Unit, "total"
	if m.Aggregate != measures.Sum {
		out.Value = "average"
		if !b.short && in.Bucket != "day" {
			out.Value = "average of its days' averages"
		}
	}
	only := measures.Only{Source: in.Source, Origin: in.Origin}
	used, held := map[measures.From]int{}, map[measures.From]int{}
	mixes := false

	// read makes the points of the totals that only holds.
	read := func(only measures.Only) ([]point, error) {
		points := []point{}
		all := map[measures.From]int{}
		defer func() {
			if len(methodsOf(m, all)) < 2 {
				for i := range points {
					points[i].ReadFrom = nil
				}
				return
			}
			mixes = true
		}()
		if b.short {
			totals, err := measures.Between(ctx, t.userID, m, bounds, only, in.Bucket == "minute")
			if err != nil {
				return nil, err
			}
			for i, each := range totals {
				if len(each) == 0 {
					continue
				}
				p := pointOf(m, each[0], startText(bounds[i], b))
				p.ReadFrom = kindsRead(map[measures.From]int{each[0].From: 1})
				points = append(points, p)
				used[each[0].From]++
				all[each[0].From]++
				for _, other := range each[1:] {
					held[other.From]++
				}
			}
			return points, nil
		}
		days, err := measures.Daily(ctx, t.userID, m, bounds[0], measures.Midnight(bounds[len(bounds)-1].Add(-time.Nanosecond)), only)
		if err != nil {
			return nil, err
		}
		for i := range bounds[:len(bounds)-1] {
			first, end := bounds[i].Format(time.DateOnly), bounds[i+1].Format(time.DateOnly)
			if i == len(bounds)-2 {
				end = "9999"
			}
			var within []measures.Day
			for _, d := range days {
				if d.Date >= first && d.Date < end {
					within = append(within, d)
				}
			}
			if len(within) == 0 {
				continue
			}
			p, read := fold(m, within)
			p.Start, p.ReadFrom = first, kindsRead(read)
			if in.Bucket == "day" {
				p.Days, p.PerDay = 0, nil
			}
			points = append(points, p)
			for from, n := range read {
				used[from] += n
				all[from] += n
			}
			for _, d := range within {
				for _, other := range d.Totals[1:] {
					held[other.From]++
				}
			}
		}
		return points, nil
	}

	if in.GroupBy == "" {
		if out.Points, err = read(only); err != nil {
			return out, err
		}
	} else {
		done := map[measures.Only]bool{}
		for _, o := range origins {
			one := measures.Only{Source: o.Source, Origin: o.Origin}
			if in.GroupBy == "source" {
				one.Origin = in.Origin
			}
			if done[one] || in.Source != "" && in.Source != o.Source || in.Origin != "" && in.Origin != o.Origin {
				continue
			}
			done[one] = true
			points, err := read(one)
			if err != nil {
				return out, err
			}
			if len(points) > 0 {
				out.Groups = append(out.Groups, series{one.Source, one.Origin, points})
			}
		}
	}
	if mixes {
		out.Notes = append(out.Notes, mixedMethods+" Each point's read_from names its kind.")
	}
	for _, r := range ranked(used) {
		if b.short {
			r.Days = 0
		}
		out.ReadFrom = append(out.ReadFrom, r)
	}
	for _, r := range ranked(held) {
		if _, ok := used[r.From]; !ok {
			if b.short {
				r.Days = 0
			}
			out.AlsoHeld = append(out.AlsoHeld, r)
		}
	}
	if len(out.Points) == 0 && len(out.Groups) == 0 {
		first, err := measures.First(ctx, t.userID, m, loc)
		if err != nil {
			return out, err
		}
		out.Notes = append(out.Notes, "No "+m.Name+" in that range; it's held from "+first.Format(time.DateOnly)+" to "+latest.Format(time.DateOnly)+".")
		if b.short {
			out.Notes = append(out.Notes, "Some sources hold only a value a day, which only day and longer buckets show.")
		}
	}
	return out, nil
}

// known checks a source and origin against those that hold the measure.
func known(in aggregateInput, name string, held []measures.From) error {
	var sources, origins []string
	for _, h := range held {
		sources = appendNew(sources, h.Source)
		if in.Source == "" || h.Source == in.Source {
			origins = appendNew(origins, h.Origin)
		}
	}
	if in.Source != "" && !slices.Contains(sources, in.Source) {
		return say("no %s from a source %q; it's held from %s", name, in.Source, strings.Join(sources, ", "))
	}
	if in.Origin != "" && !slices.Contains(origins, in.Origin) {
		return say("no %s from an origin %q; its origins are %s", name, in.Origin, strings.Join(origins, ", "))
	}
	return nil
}

func pointOf(m *measures.Measure, total measures.Total, start string) point {
	p := point{Start: start, Value: round(total.Value(m.Aggregate))}
	if m.Aggregate != measures.Sum && total.Count > 1 {
		p.Min, p.Max = new(round(total.Min)), new(round(total.Max))
	}
	return p
}

// fold makes one point of several days, each read from its first total: the
// sum of sums, or the mean of the days' means. It also gives what the days
// were read from.
func fold(m *measures.Measure, days []measures.Day) (point, map[measures.From]int) {
	read := map[measures.From]int{}
	var sum float64
	low, high, count := math.Inf(1), math.Inf(-1), int64(0)
	for _, d := range days {
		total := d.Totals[0]
		read[total.From]++
		sum += total.Value(m.Aggregate)
		low, high, count = min(low, total.Min), max(high, total.Max), count+total.Count
	}
	mean := round(sum / float64(len(days)))
	p := point{Days: len(days)}
	if m.Aggregate == measures.Sum {
		p.Value, p.PerDay = round(sum), &mean
		return p, read
	}
	p.Value = mean
	if count > 1 {
		p.Min, p.Max = new(round(low)), new(round(high))
	}
	return p, read
}

// mixedMethods is what to make of values that methodsOf tells apart.
const mixedMethods = "Some days are a figure the source worked out for the day, and others the average of its readings, so an average over them, or a change from one to the other, mixes methods."

// methodsOf is the ways the values of a measure were come by. A source's
// figure for a day isn't the average of the readings it keeps, while a sum is
// the same count whichever holds it.
func methodsOf(m *measures.Measure, read map[measures.From]int) []string {
	if m.Aggregate == measures.Sum {
		return nil
	}
	var out []string
	for from := range read {
		if measures.Civil(from.Kind) {
			out = appendNew(out, "day")
		} else {
			out = appendNew(out, "readings")
		}
	}
	slices.Sort(out)
	return out
}

// kindsRead is the sources and kinds that values were read from, in order.
func kindsRead(read map[measures.From]int) []string {
	var out []string
	for from := range read {
		out = appendNew(out, from.Source+" "+from.Kind)
	}
	slices.Sort(out)
	return out
}

func ranked(read map[measures.From]int) []readFrom {
	out := make([]readFrom, 0, len(read))
	for from, days := range read {
		out = append(out, readFrom{from, days})
	}
	slices.SortFunc(out, func(a, b readFrom) int {
		return cmp.Or(b.Days-a.Days, strings.Compare(a.Source+a.Kind+a.Origin, b.Source+b.Kind+b.Origin))
	})
	return out
}

func (t tools) aggregateSessions(ctx context.Context, in aggregateInput, b bucket, loc *time.Location) (aggregateOutput, error) {
	if b.short {
		return aggregateOutput{}, say("%s are by day, week or month", in.Measure)
	}
	if in.GroupBy != "" || in.Source != "" || in.Origin != "" {
		return aggregateOutput{}, say("%s is one of each whichever sources recorded it; list_%s narrows by source and origin", in.Measure,
			map[string]string{"sleep": "sleep", "workouts": "activities"}[in.Measure])
	}
	sessionType := measures.Workout
	if in.Measure == "sleep" {
		sessionType = measures.Sleep
	}
	newest, err := measures.Newest(ctx, t.userID, sessionType, time.Now().AddDate(0, 0, 1), 1, nil)
	if err != nil {
		return aggregateOutput{}, err
	}
	if len(newest) == 0 {
		return aggregateOutput{}, say("the warehouse holds no %s", in.Measure)
	}
	bounds, err := spanOf(in, b, newest[0].End, loc)
	if err != nil {
		return aggregateOutput{}, err
	}
	out := newAggregate(in, bounds, loc)
	from, to := bounds[0], bounds[len(bounds)-1]
	if sessionType == measures.Workout {
		workouts, err := t.workouts(ctx, from, to)
		if err != nil {
			return out, err
		}
		if in.Sport != "" {
			if workouts, err = t.ofSport(ctx, workouts, in.Sport); err != nil {
				return out, err
			}
		}
		out.Unit, out.Value = "workouts", "how many, with their distance and minutes together"
		for i := range bounds[:len(bounds)-1] {
			p := point{Start: startText(bounds[i], b)}
			var distance, minutes float64
			for _, w := range workouts {
				if w.Start.Before(bounds[i]) || !w.Start.Before(bounds[i+1]) {
					continue
				}
				p.Value++
				minutes += moving(w.Session) / 60
				if w.DistanceMeters != nil {
					distance += *w.DistanceMeters
				}
			}
			if p.Value > 0 {
				p.Minutes = new(round(minutes))
				if distance > 0 {
					p.Distance = new(round(distance))
				}
				out.Points = append(out.Points, p)
			}
		}
		return out, nil
	}
	sleeps, err := t.sleeps(ctx, from, to)
	if err != nil {
		return out, err
	}
	nights := measures.Nights(sleeps, loc)
	out.Unit, out.Value = "min", "average asleep a night, without naps"
	if in.Bucket == "day" {
		out.Value = "asleep in the night that ended on the day, without naps"
	}
	for i := range bounds[:len(bounds)-1] {
		var sum float64
		var n int
		for day := bounds[i]; day.Before(bounds[i+1]); day = measures.NextDay(day) {
			if night, ok := nights[day.Format(time.DateOnly)]; ok {
				sum += night.Asleep()
				n++
			}
		}
		if n > 0 {
			p := point{Start: startText(bounds[i], b), Value: round(sum / float64(n))}
			if in.Bucket != "day" {
				p.Days = n
			}
			out.Points = append(out.Points, p)
		}
	}
	return out, nil
}

func (t tools) aggregateKind(ctx context.Context, in aggregateInput, b bucket, loc *time.Location) (aggregateOutput, error) {
	if in.Source == "" {
		return aggregateOutput{}, say("kind needs its source")
	}
	if in.GroupBy != "" || in.Origin != "" {
		return aggregateOutput{}, say("origin and group_by are for measures; a raw kind's records are aggregated together")
	}
	kind, err := t.kind(ctx, in.Source, in.Kind)
	if err != nil {
		return aggregateOutput{}, err
	}
	if kind.Last == nil {
		return aggregateOutput{}, say("the records of %s have no times to aggregate by", in.Kind)
	}
	civil := measures.Civil(in.Kind)
	if civil {
		if b.short {
			return aggregateOutput{}, say("%s holds a value a day; ask by day, week or month", in.Kind)
		}
		// Its dates are kept as midnights in UTC, whatever the timezone.
		loc = time.UTC
	}
	path := ""
	if in.Path != "" {
		if path = warehouse.Path(in.Path); !warehouse.ValidPath(ctx, path) {
			return aggregateOutput{}, say("path %q isn't a field or an SQL/JSON path, such as $.samples[*].beatsPerMinute; describe_kind lists the kind's paths", in.Path)
		}
	}
	bounds, err := spanOf(in, b, *kind.Last, loc)
	if err != nil {
		return aggregateOutput{}, err
	}
	out := newAggregate(in, bounds, loc)
	out.Value = "average of the values in it"
	if path == "" {
		out.Value = "how many records"
	}
	rows, err := warehouse.Aggregates(ctx, t.userID, in.Source, in.Kind, path, bounds)
	if err != nil {
		return out, err
	}
	var records, values int64
	for i, r := range rows {
		records, values = records+r.Records, values+r.Count
		switch {
		case path == "" && r.Records > 0:
			out.Points = append(out.Points, point{Start: startText(bounds[i], b), Value: float64(r.Records)})
		case r.Count > 0:
			out.Points = append(out.Points, point{Start: startText(bounds[i], b), Value: round(*r.Sum / float64(r.Count)),
				Sum: rounded(r.Sum), Count: r.Count, Min: rounded(r.Min), Max: rounded(r.Max)})
		}
	}
	switch {
	case records == 0:
		out.Notes = append(out.Notes, "No records in that range; they run from "+kind.First.In(loc).Format(time.DateOnly)+" to "+kind.Last.In(loc).Format(time.DateOnly)+".")
	case path != "" && values == 0:
		return out, say("%s matches no number in the %d records in that range; describe_kind lists the kind's paths", in.Path, records)
	}
	if civil {
		out.Notes = append(out.Notes, "This kind holds a value for each date, so the timezone doesn't move it.")
	}
	if len(measures.Of(in.Source, in.Kind)) > 0 {
		out.Notes = append(out.Notes, "Several devices or apps may have recorded the same here, and all are counted; the "+measures.Of(in.Source, in.Kind)[0].Measure.Name+" measure reads one a day.")
	}
	return out, nil
}

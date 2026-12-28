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

// zone is the timezone days are in: the one named, or the person's latest.
func (t tools) zone(ctx context.Context, name string) (*time.Location, error) {
	if name == "" {
		return measures.UTCOffset(ctx, t.userID)
	}
	if at, err := time.Parse("-07:00", name); err == nil {
		_, offset := at.Zone()
		return measures.Zone(offset), nil
	}
	if loc, err := time.LoadLocation(name); err == nil && name != "Local" {
		return loc, nil
	}
	return nil, say("unknown timezone %q; give an IANA name, such as Europe/London, or an offset, such as +05:30", name)
}

// parseTime reads a time, or a date as the start of its day.
func parseTime(value string, loc *time.Location) (at time.Time, date bool, err error) {
	if at, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return at.In(loc), false, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if at, err := time.ParseInLocation(layout, value, loc); err == nil {
			return at, false, nil
		}
	}
	if at, err := time.ParseInLocation(time.DateOnly, value, loc); err == nil {
		return at, true, nil
	}
	return time.Time{}, false, say("%q isn't a date, such as 2026-01-31, or a time, such as 2026-01-31T07:30", value)
}

// parseRange reads a range whose ends may each be left out. A last date is
// in the range; a last time isn't.
func parseRange(from, to string, loc *time.Location) (start, end *time.Time, err error) {
	if from != "" {
		at, _, err := parseTime(from, loc)
		if err != nil {
			return nil, nil, say("from: %v", err)
		}
		start = &at
	}
	if to != "" {
		at, date, err := parseTime(to, loc)
		if err != nil {
			return nil, nil, say("to: %v", err)
		}
		if date {
			at = measures.NextDay(at)
		}
		end = &at
	}
	if start != nil && end != nil && !end.After(*start) {
		return nil, nil, say("to must be after from")
	}
	return start, end, nil
}

func limitOf(given, fallback, most int) (int, error) {
	switch {
	case given == 0:
		return fallback, nil
	case given < 1 || given > most:
		return 0, say("limit must be from 1 to %d", most)
	}
	return given, nil
}

// closest is the names nearest to one that isn't among them.
func closest(name string, names []string) string {
	name = strings.ToLower(name)
	type near struct {
		name  string
		steps int
	}
	all := make([]near, 0, len(names))
	for _, n := range names {
		steps := edits(name, strings.ToLower(n))
		if lower := strings.ToLower(n); name != "" && (strings.Contains(lower, name) || strings.Contains(name, lower)) {
			steps = 0
		}
		all = append(all, near{n, steps})
	}
	slices.SortStableFunc(all, func(a, b near) int { return cmp.Compare(a.steps, b.steps) })
	out := make([]string, 0, 5)
	for _, n := range all[:min(5, len(all))] {
		out = append(out, n.name)
	}
	return strings.Join(out, ", ")
}

// edits is how many letters to add, drop or change to turn one into another.
func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		last := row[0]
		row[0] = i + 1
		for j := range len(b) {
			change := last
			if a[i] != b[j] {
				change++
			}
			last = row[j+1]
			row[j+1] = min(change, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}

// kind finds a raw kind the person holds, or says which names are near.
func (t tools) kind(ctx context.Context, source, kind string) (*warehouse.Kind, error) {
	one, err := warehouse.Holds(ctx, t.userID, source, kind)
	if err != nil || one != nil {
		return one, err
	}
	held, err := measures.Inventory(ctx, t.userID)
	if err != nil {
		return nil, err
	}
	var sources, kinds, elsewhere []string
	for _, k := range held {
		if !slices.Contains(sources, k.Source) {
			sources = append(sources, k.Source)
		}
		if k.Source == source {
			kinds = append(kinds, k.Kind)
		}
		if k.Kind == kind {
			elsewhere = append(elsewhere, k.Source)
		}
	}
	switch {
	case len(held) == 0:
		note, err := t.building(ctx)
		if err != nil {
			return nil, err
		}
		return nil, say("%s", strings.TrimSpace("the warehouse holds no records of that kind. "+note))
	case len(kinds) == 0:
		return nil, say("no source %q; the sources are %s", source, strings.Join(sources, ", "))
	case len(elsewhere) > 0:
		return nil, say("%s holds no kind %q, but %s does", source, kind, strings.Join(elsewhere, ", "))
	}
	return nil, say("%s holds no kind %q; the closest are %s", source, kind, closest(kind, kinds))
}

// clock is a time in the timezone, to the second.
func clock(at time.Time, loc *time.Location) string {
	return at.In(loc).Format("2006-01-02T15:04:05-07:00")
}

// round keeps numbers short: two decimals, or none that matter over 1000.
func round(v float64) float64 {
	if math.Abs(v) >= 1000 {
		return math.Round(v)
	}
	return math.Round(v*100) / 100
}

func rounded(v *float64) *float64 {
	if v == nil {
		return nil
	}
	return new(round(*v))
}

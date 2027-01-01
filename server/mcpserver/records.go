package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"app/measures"
	"app/warehouse"
)

type describeInput struct {
	Source string `json:"source" jsonschema:"the source, as overview names it"`
	Kind   string `json:"kind" jsonschema:"the raw kind, as overview names it"`
}

type describeOutput struct {
	Source  string            `json:"source"`
	Kind    string            `json:"kind"`
	First   string            `json:"first,omitempty"`
	Last    string            `json:"last,omitempty"`
	Time    string            `json:"time" jsonschema:"what a record's recorded_at is"`
	Gives   []string          `json:"gives,omitempty" jsonschema:"the measures read from it, which are easier to use"`
	Sampled int               `json:"sampled" jsonschema:"how many of the latest records the fields are of"`
	Fields  []warehouse.Field `json:"fields"`
	Latest  *recordItem       `json:"latest_record,omitempty"`
	Notes   []string          `json:"notes,omitempty"`
}

// mostFields is the most fields a description lists.
const mostFields = 150

func (t tools) describeKind(ctx context.Context, in describeInput) (describeOutput, error) {
	kind, err := t.kind(ctx, in.Source, in.Kind)
	if err != nil {
		return describeOutput{}, err
	}
	loc, err := t.zone(ctx, "")
	if err != nil {
		return describeOutput{}, err
	}
	out := describeOutput{Source: in.Source, Kind: in.Kind, Fields: []warehouse.Field{}}
	if civil := measures.Civil(in.Kind); civil {
		out.Time, loc = "the date the value is of, as midnight UTC, whatever the timezone", time.UTC
	} else {
		out.Time = "when it was measured, or when what it measures began"
	}
	if kind.First != nil {
		out.First, out.Last = clock(*kind.First, loc), clock(*kind.Last, loc)
	} else {
		out.Time = "none: its records have no time"
	}
	for _, m := range measures.Of(in.Source, in.Kind) {
		gives := fmt.Sprintf("%s in %s, from %s", m.Measure.Name, m.Measure.Unit, m.Reading.Path)
		if m.Reading.Factor != 1 {
			gives += fmt.Sprintf(" times %g", m.Reading.Factor)
		}
		out.Gives = append(out.Gives, gives)
	}
	switch measures.SessionType(in.Source, in.Kind) {
	case measures.Sleep:
		out.Gives = append(out.Gives, "sleeps, in list_sleep")
	case measures.Workout:
		out.Gives = append(out.Gives, "workouts, in list_activities")
	}
	fields, latest, read, err := warehouse.Fields(ctx, t.userID, in.Source, in.Kind)
	if err != nil {
		return out, err
	}
	if latest == nil {
		out.Notes = append(out.Notes, "All its records are deleted.")
		return out, nil
	}
	if len(fields) > mostFields {
		out.Notes = append(out.Notes, fmt.Sprintf("Only %d of its %d fields are listed.", mostFields, len(fields)))
		fields = fields[:mostFields]
	}
	out.Fields, out.Sampled = fields, read
	if len(latest.Payload) <= pageBytes/3 {
		item, err := itemOf(*latest, loc)
		if err != nil {
			return out, err
		}
		out.Latest = &item
	} else {
		out.Notes = append(out.Notes, fmt.Sprintf("The latest record is long; get_record gives it as record_id %d.", latest.ID))
	}
	return out, nil
}

type recordItem struct {
	RecordID   int64  `json:"record_id"`
	RecordedAt string `json:"recorded_at,omitempty"`
	Payload    any    `json:"payload" jsonschema:"what the source sent, or the fields asked for by path"`
}

// recordedAt is a record's time in the timezone, or its date for a kind of
// dates.
func recordedAt(r warehouse.Record, loc *time.Location) string {
	switch {
	case r.RecordedAt == nil:
		return ""
	case measures.Civil(r.Kind):
		return r.RecordedAt.UTC().Format(time.DateOnly)
	}
	return clock(*r.RecordedAt, loc)
}

func decode(payload json.RawMessage) (any, error) {
	var out any
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	err := decoder.Decode(&out)
	return out, err
}

func itemOf(r warehouse.Record, loc *time.Location) (recordItem, error) {
	payload, err := decode(r.Payload)
	return recordItem{RecordID: r.ID, RecordedAt: recordedAt(r, loc), Payload: payload}, err
}

type recordsInput struct {
	Source   string   `json:"source" jsonschema:"the source, as overview names it"`
	Kind     string   `json:"kind" jsonschema:"the raw kind, as overview names it"`
	From     string   `json:"from,omitempty" jsonschema:"first day such as 2026-11-01, or a time such as 2026-11-01T07:30"`
	To       string   `json:"to,omitempty" jsonschema:"last day, included, or a time, not included"`
	Fields   []string `json:"fields,omitempty" jsonschema:"only these: field names, with dots into nested ones, or paths as describe_kind gives them"`
	Order    string   `json:"order,omitempty" jsonschema:"desc for newest first, which is the default, or asc"`
	Limit    int      `json:"limit,omitempty" jsonschema:"most records in a page, 1 to 500; 50 when not given"`
	Cursor   string   `json:"cursor,omitempty" jsonschema:"the next of the page before, with the rest as it was"`
	Timezone string   `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
}

type recordsOutput struct {
	Timezone string       `json:"timezone"`
	Records  []recordItem `json:"records"`
	Next     string       `json:"next,omitempty" jsonschema:"there are more; give this as cursor"`
	Notes    []string     `json:"notes,omitempty"`
}

func (t tools) queryRecords(ctx context.Context, in recordsInput) (recordsOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return recordsOutput{}, err
	}
	out := recordsOutput{Timezone: loc.String(), Records: []recordItem{}}
	kind, err := t.kind(ctx, in.Source, in.Kind)
	if err != nil {
		return out, err
	}
	if in.Order != "" && in.Order != "asc" && in.Order != "desc" {
		return out, say("order is desc or asc")
	}
	limit, err := limitOf(in.Limit, 50, 500)
	if err != nil {
		return out, err
	}
	days := loc
	if measures.Civil(in.Kind) {
		days = time.UTC
	}
	from, to, err := parseRange(in.From, in.To, days)
	if err != nil {
		return out, err
	}
	paths := make([]string, len(in.Fields))
	for i, field := range in.Fields {
		if paths[i] = warehouse.Path(field); !warehouse.ValidPath(ctx, paths[i]) {
			return out, say("field %q isn't a field's name or path; describe_kind lists the kind's", field)
		}
	}
	page, err := warehouse.Records(ctx, t.userID, warehouse.Query{Source: in.Source, Kind: in.Kind, From: from, To: to,
		Paths: paths, OldestFirst: in.Order == "asc", Cursor: in.Cursor, Limit: limit, Bytes: pageBytes})
	if errors.Is(err, warehouse.ErrCursor) {
		return out, say("%v", err)
	}
	if err != nil {
		return out, err
	}
	out.Next = page.Next
	for _, r := range page.Records {
		item, err := itemOf(r, loc)
		if err != nil {
			return out, err
		}
		out.Records = append(out.Records, item)
	}
	switch {
	case len(page.Records) == 0 && kind.First == nil:
		out.Notes = append(out.Notes, "This kind's records have no times, so they can't be listed by time; describe_kind gives the latest.")
	case len(page.Records) == 0 && in.Cursor == "":
		out.Notes = append(out.Notes, "No records in that range; they run from "+clock(*kind.First, days)+" to "+clock(*kind.Last, days)+".")
	case page.Empty > 0 && page.Empty == len(page.Records):
		out.Notes = append(out.Notes, "None of these records hold the fields asked for; describe_kind lists the kind's.")
	case len(page.Records) == 1 && len(page.Records[0].Payload) > pageBytes:
		out.Notes = append(out.Notes, "This record is long; name fields to get less of it.")
	}
	return out, nil
}

type recordInput struct {
	RecordID int64  `json:"record_id" jsonschema:"the record_id another tool gave"`
	Timezone string `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
}

type recordOutput struct {
	RecordID   int64         `json:"record_id"`
	Source     string        `json:"source"`
	Kind       string        `json:"kind"`
	RecordedAt string        `json:"recorded_at,omitempty"`
	ReceivedAt string        `json:"received_at"`
	Revision   int           `json:"revision"`
	Payload    any           `json:"payload,omitempty" jsonschema:"what the source sent"`
	Sleep      *sleepItem    `json:"sleep,omitempty"`
	Stages     []stageItem   `json:"stages,omitempty" jsonschema:"the sleep's stages, in order"`
	Activity   *activityItem `json:"activity,omitempty"`
	HeartRate  *duringItem   `json:"heart_rate,omitempty" jsonschema:"the heart rate during the workout"`
	Notes      []string      `json:"notes,omitempty"`
}

type stageItem struct {
	Start   string  `json:"start"`
	Minutes float64 `json:"min"`
	Stage   string  `json:"stage"`
}

type duringItem struct {
	Unit     string        `json:"unit"`
	Bucket   string        `json:"bucket"`
	ReadFrom measures.From `json:"read_from"`
	Average  float64       `json:"average"`
	Max      float64       `json:"max"`
	Points   []point       `json:"points"`

	mixed bool
}

func (t tools) getRecord(ctx context.Context, in recordInput) (recordOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return recordOutput{}, err
	}
	r, err := warehouse.Find(ctx, t.userID, in.RecordID)
	if err != nil {
		return recordOutput{}, err
	}
	if r == nil {
		return recordOutput{}, say("no record %d; the lists and query_records give record_ids", in.RecordID)
	}
	out := recordOutput{RecordID: r.ID, Source: r.Source, Kind: r.Kind, RecordedAt: recordedAt(*r, loc),
		ReceivedAt: clock(r.ReceivedAt, loc), Revision: r.Revision}
	if r.ID != in.RecordID {
		out.Notes = append(out.Notes, "The record has changed since; this is its latest revision.")
	}
	if r.Deleted {
		out.Notes = append(out.Notes, "Its source has deleted it.")
		return out, nil
	}
	if len(r.Payload) > 2*pageBytes {
		out.Notes = append(out.Notes, "The payload is too long to give whole; query_records with fields reads parts of it.")
	} else if out.Payload, err = decode(r.Payload); err != nil {
		return out, err
	}
	o, err := t.occasionOf(ctx, r)
	if err != nil || o == nil {
		return out, err
	}
	preferred := o.Session
	leadWith(o, r.ID)
	if o.Type == measures.Sleep {
		day := measures.Midnight(preferred.End.In(loc))
		sleeps, err := t.sleeps(ctx, day, measures.NextDay(day))
		if err != nil {
			return out, err
		}
		out.Sleep = new(sleepItemOf(*o, isNap(preferred, measures.Nights(sleeps, loc), loc), loc))
		stages, err := measures.Stages(ctx, t.userID, o.Session)
		if err != nil {
			return out, err
		}
		for _, s := range stages {
			out.Stages = append(out.Stages, stageItem{s.Start.In(loc).Format("15:04"), round(s.End.Sub(s.Start).Minutes()), s.Stage})
		}
		return out, nil
	}
	items, err := t.activityItems(ctx, []measures.Occasion{*o}, loc)
	if err != nil {
		return out, err
	}
	out.Activity = &items[0]
	out.HeartRate, err = t.heartRateDuring(ctx, o.Start.In(loc), o.End.In(loc), loc)
	if err == nil && out.HeartRate == nil {
		out.Notes = append(out.Notes, "No source holds heart rate readings during it.")
	}
	if err == nil && out.HeartRate != nil && out.HeartRate.mixed {
		out.Notes = append(out.Notes, "The workout runs past midnight, and its heart rate is read from another device or app on each day; read_from is the last.")
	}
	return out, err
}

// occasionOf is the sleep or workout a record is of, or nil when it's of
// neither.
func (t tools) occasionOf(ctx context.Context, r *warehouse.Record) (*measures.Occasion, error) {
	sessionType := measures.SessionType(r.Source, r.Kind)
	if sessionType == "" || r.RecordedAt == nil {
		return nil, nil
	}
	// A Fit file's record is of when its track begins, which may be days
	// before the workout.
	for _, at := range []time.Time{*r.RecordedAt, measures.FitFileStart(r.Payload)} {
		if at.IsZero() {
			continue
		}
		near, err := measures.Sessions(ctx, t.userID, sessionType, at.AddDate(0, 0, -1), at.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		for _, o := range near {
			if o.RecordID == r.ID || slices.ContainsFunc(o.Copies, func(c measures.Session) bool { return c.RecordID == r.ID }) {
				return &o, nil
			}
		}
	}
	return nil, nil
}

// leadWith puts the record with the id first, and the one it takes the place
// of among the copies.
func leadWith(o *measures.Occasion, id int64) {
	for i, c := range o.Copies {
		if c.RecordID == id {
			o.Session, o.Copies[i] = c, o.Session
			return
		}
	}
}

func (t tools) heartRateDuring(ctx context.Context, from, to time.Time, loc *time.Location) (*duringItem, error) {
	bucket := "minute"
	if to.Sub(from) > 3*time.Hour {
		bucket = "15min"
	}
	b := buckets[bucket]
	bounds := []time.Time{}
	for at := startOf(bucket, from); at.Before(to); at = b.next(at) {
		if len(bounds) == mostPoints {
			break
		}
		bounds = append(bounds, at)
	}
	if len(bounds) == 0 {
		return nil, nil
	}
	bounds = append(bounds, b.next(bounds[len(bounds)-1]))
	m := measures.Find("heart_rate")
	totals, err := measures.Between(ctx, t.userID, m, bounds, measures.Only{}, bucket == "minute")
	if err != nil {
		return nil, err
	}
	out := &duringItem{Unit: m.Unit, Bucket: bucket}
	var sum float64
	var count int64
	for i, all := range totals {
		if len(all) == 0 {
			continue
		}
		out.mixed = out.mixed || count > 0 && out.ReadFrom != all[0].From
		out.ReadFrom = all[0].From
		out.Points = append(out.Points, pointOf(m, all[0], bounds[i].In(loc).Format("15:04")))
		sum, count, out.Max = sum+all[0].Sum, count+all[0].Count, max(out.Max, all[0].Max)
	}
	if count == 0 {
		return nil, nil
	}
	out.Average = round(sum / float64(count))
	return out, nil
}

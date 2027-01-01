package googlehealth

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/actions"
	"app/connections"
	"app/stopping"
)

// How a data type's points are placed in time, which decides how a list
// request filters them.
type shape int

const (
	// An interval point has interval.startTime and endTime.
	interval shape = iota
	// A sample point has sampleTime.physicalTime.
	sample
	// A daily point has a date in the person's timezone.
	daily
	// A sleep session is filtered by when it ended.
	sleepSession
	// An exercise session is filtered by its civil (local) start time.
	exerciseSession
)

// dataType is one of the API's data types that the sync lists: its name in
// URLs, its field in a data point, its scope, and how much history one
// window reads.
type dataType struct {
	Name   string
	Field  string
	Shape  shape
	Scope  string
	Window time.Duration
	// Derived is a type the API works out for any day asked for, centuries
	// back, whether or not the person has data then.
	Derived bool
}

// beta is the data types that only the API's beta channel, v4beta, serves.
// Google may change or remove them without notice
// (developers.google.com/health/about#beta-channel).
var beta = []string{
	"speed", "step-cadence", "stride-length", "running-vertical-oscillation", "heart-rate-notification", "skin-temperature-sensors",
}

const day = 24 * time.Hour

// dataTypes is every data type of the granted read scopes that the API
// lists. Each is synced only when its scope was granted.
var dataTypes = []dataType{
	{"steps", "steps", interval, scopeActivity, 30 * day, false},
	{"distance", "distance", interval, scopeActivity, 30 * day, false},
	{"active-zone-minutes", "activeZoneMinutes", interval, scopeActivity, 30 * day, false},
	{"active-minutes", "activeMinutes", interval, scopeActivity, 30 * day, false},
	{"active-energy-burned", "activeEnergyBurned", interval, scopeActivity, 30 * day, false},
	{"time-in-heart-rate-zone", "timeInHeartRateZone", interval, scopeActivity, 30 * day, false},
	{"sedentary-period", "sedentaryPeriod", interval, scopeActivity, 90 * day, false},
	{"altitude", "altitude", interval, scopeActivity, 90 * day, false},
	{"activity-level", "activityLevel", interval, scopeActivity, 30 * day, false},
	{"swim-lengths-data", "swimLengthsData", interval, scopeActivity, 365 * day, false},
	{"vo2-max", "vo2Max", sample, scopeActivity, 365 * day, false},
	{"run-vo2-max", "runVo2Max", sample, scopeActivity, 365 * day, false},
	{"daily-vo2-max", "dailyVo2Max", daily, scopeActivity, 365 * day, false},
	{"speed", "speed", sample, scopeActivity, 30 * day, false},
	{"step-cadence", "stepCadence", sample, scopeActivity, 30 * day, false},
	{"stride-length", "strideLength", sample, scopeActivity, 30 * day, false},
	{"running-vertical-oscillation", "runningVerticalOscillation", sample, scopeActivity, 30 * day, false},
	{"exercise", "exercise", exerciseSession, scopeActivity, 90 * day, false},
	{"heart-rate", "heartRate", sample, scopeMetrics, 3 * day, false},
	{"heart-rate-notification", "heartRateNotification", interval, scopeMetrics, 365 * day, false},
	{"heart-rate-variability", "heartRateVariability", sample, scopeMetrics, 90 * day, false},
	{"oxygen-saturation", "oxygenSaturation", sample, scopeMetrics, 30 * day, false},
	{"respiratory-rate-sleep-summary", "respiratoryRateSleepSummary", sample, scopeMetrics, 365 * day, false},
	{"weight", "weight", sample, scopeMetrics, 365 * day, false},
	{"body-fat", "bodyFat", sample, scopeMetrics, 365 * day, false},
	{"height", "height", sample, scopeMetrics, 365 * day, false},
	{"core-body-temperature", "coreBodyTemperature", sample, scopeMetrics, 365 * day, false},
	{"blood-glucose", "bloodGlucose", sample, scopeMetrics, 365 * day, false},
	{"skin-temperature-sensors", "skinTemperatureSensors", sample, scopeMetrics, 30 * day, false},
	{"daily-resting-heart-rate", "dailyRestingHeartRate", daily, scopeMetrics, 365 * day, false},
	{"daily-heart-rate-variability", "dailyHeartRateVariability", daily, scopeMetrics, 365 * day, false},
	{"daily-heart-rate-zones", "dailyHeartRateZones", daily, scopeMetrics, 365 * day, true},
	{"daily-oxygen-saturation", "dailyOxygenSaturation", daily, scopeMetrics, 365 * day, false},
	{"daily-respiratory-rate", "dailyRespiratoryRate", daily, scopeMetrics, 365 * day, false},
	{"daily-sleep-temperature-derivations", "dailySleepTemperatureDerivations", daily, scopeMetrics, 365 * day, false},
	{"sleep", "sleep", sleepSession, scopeSleep, 90 * day, false},
}

// Trailing is how far back every sync reads again, for points the person's
// devices sent late or changed.
const Trailing = 3 * day

// Kind is the raw records' kind of a data type: its name in snake case.
func Kind(dataType string) string {
	return strings.ReplaceAll(dataType, "-", "_")
}

// cursor is how far a data type's history has been read: everything from
// Before on, and all of it once Done.
type cursor struct {
	Before time.Time `json:"before"`
	Done   bool      `json:"done"`
}

// Sync reads the trailing days of each granted data type, then goes on
// reading their history, window by window back from where the last run
// stopped, until the run's deadline or until its worker is told to stop.
func (Provider) Sync(ctx context.Context, run *connections.Run) (bool, error) {
	a := newAPI(ctx, run.Tokens)
	a.stop = stopping.Done(ctx)
	granted := strings.Fields(run.Connection.Scopes)
	now := date.Now(ctx)
	var types []dataType
	for _, t := range dataTypes {
		if slices.Contains(granted, t.Scope) {
			types = append(types, t)
		}
	}

	var failed []string
	// fail keeps a data type's failure and goes on with the others, unless
	// the failure stops them all.
	fail := func(t dataType, err error) error {
		if errors.Is(err, connections.ErrNotLinked) || errors.Is(err, connections.ErrRelink) ||
			errors.Is(err, connections.ErrNotEnabled) || errors.Is(err, connections.ErrStopped) || ctx.Err() != nil {
			return err
		}
		slog.WarnContext(ctx, "google health data type not synced", "connection", run.Connection.ID, "data_type", t.Name, "error", err)
		failed = append(failed, label(t))
		return nil
	}

	cursors := make(map[string]*cursor, len(types))
	for _, t := range types {
		c := &cursor{}
		found, err := run.Cursor(t.Name, c)
		if err != nil {
			return false, err
		}
		from := now.Add(-Trailing)
		if err := a.read(ctx, run, t, from, time.Time{}); err != nil {
			if err := fail(t, err); err != nil {
				return false, err
			}
			continue
		}
		if !found {
			c.Before = from
			if err := run.SaveCursor(ctx, t.Name, c); err != nil {
				return false, err
			}
		}
		cursors[t.Name] = c
	}

	more, err := a.history(ctx, run, types, cursors, fail)
	if err != nil {
		return false, err
	}
	switch len(failed) {
	case 0:
		return more, nil
	case len(types):
		return false, errors.New("no data type could be read")
	}
	// A failed type waits for the next sync rather than asking for a run of
	// its own, so one the API always refuses doesn't keep runs coming.
	return more, &connections.Incomplete{Missing: failed}
}

// oldest is as far back as any history is read.
var oldest = time.Unix(0, 0).UTC()

// history reads the types' history a window of each at a time, so a long one
// holds up no other, and says whether the run's deadline left any unread.
// Then come the derived types, back to the person's earliest other record.
func (a *api) history(ctx context.Context, run *connections.Run, types []dataType, cursors map[string]*cursor, fail func(dataType, error) error) (more bool, err error) {
	for _, derived := range []bool{false, true} {
		var unread []dataType
		for _, t := range types {
			if c := cursors[t.Name]; t.Derived == derived && c != nil && !c.Done {
				unread = append(unread, t)
			}
		}
		if len(unread) == 0 {
			continue
		}
		floor := oldest
		if derived {
			if floor, err = earliest(ctx, run); err != nil {
				return false, err
			}
		}
		for len(unread) > 0 {
			var left []dataType
			for _, t := range unread {
				if !date.Now(ctx).Before(run.Deadline) {
					return true, nil
				}
				c := cursors[t.Name]
				if err := a.backfill(ctx, run, t, c, floor); err != nil {
					if err := fail(t, err); err != nil {
						return false, err
					}
					continue
				}
				if err := run.SaveCursor(ctx, t.Name, c); err != nil {
					return false, err
				}
				if !c.Done {
					left = append(left, t)
				}
			}
			unread = left
		}
	}
	return false, nil
}

// earliest is the day of the person's earliest record of the types that
// aren't derived, or now without any. Each type's is the first entry of its
// part of the index.
func earliest(ctx context.Context, run *connections.Run) (time.Time, error) {
	var kinds []string
	for _, t := range dataTypes {
		if !t.Derived {
			kinds = append(kinds, Kind(t.Name))
		}
	}
	first, err := db.Select[*time.Time](ctx, `
		select min(r.at) from unnest(string_to_array(?, ',')) as k(kind)
		cross join lateral (
			select min(recorded_at) as at from raw_records where user_id = ? and source = ? and kind = k.kind
		) r`,
		strings.Join(kinds, ","), run.Connection.UserID, ID)
	if err != nil {
		return time.Time{}, err
	}
	if len(first) == 0 || first[0] == nil {
		return date.Now(ctx), nil
	}
	at := first[0].UTC().Truncate(day)
	if at.Before(oldest) {
		at = oldest
	}
	return at, nil
}

// labels name the data types whose own name doesn't read as words.
var labels = map[string]string{
	"active-energy-burned":                "active calories",
	"time-in-heart-rate-zone":             "time in heart rate zones",
	"sedentary-period":                    "sedentary time",
	"heart-rate-notification":             "heart rate notifications",
	"skin-temperature-sensors":            "skin temperature",
	"swim-lengths-data":                   "swim lengths",
	"vo2-max":                             "VO2 max",
	"run-vo2-max":                         "running VO2 max",
	"daily-vo2-max":                       "daily VO2 max",
	"oxygen-saturation":                   "blood oxygen",
	"daily-oxygen-saturation":             "daily blood oxygen",
	"respiratory-rate-sleep-summary":      "breathing rate in sleep",
	"daily-respiratory-rate":              "daily breathing rate",
	"daily-sleep-temperature-derivations": "sleep temperature",
}

// label is the data type's name in words for people.
func label(t dataType) string {
	return cmp.Or(labels[t.Name], strings.ReplaceAll(t.Name, "-", " "))
}

// backfill reads the window of history before the cursor, then moves the
// cursor past it to the next point the API holds, skipping the time between
// that has none, or marks it done when there is none from floor on.
func (a *api) backfill(ctx context.Context, run *connections.Run, t dataType, c *cursor, floor time.Time) error {
	if !c.Before.After(floor) {
		c.Done = true
		return nil
	}
	start := c.Before.Add(-t.Window)
	if start.Before(floor) {
		start = floor
	}
	if err := a.read(ctx, run, t, start, c.Before); err != nil {
		return err
	}
	if start.Equal(floor) {
		c.Before, c.Done = start, true
		return nil
	}
	older, err := a.list(ctx, t, url.Values{"pageSize": {"1"}, "filter": {filter(t, floor, start)}})
	if err != nil {
		return err
	}
	if len(older.DataPoints) == 0 {
		c.Before, c.Done = start, true
		return nil
	}
	c.Before = start
	// The point's time is in the API's own terms only roughly (a civil time
	// or a date may be a timezone away, a session filtered by its end), so
	// the next window ends two days after it; reading a point twice
	// changes nothing.
	if at, ok := pointTime(t, older.DataPoints[0]); ok && at.Add(2*day).Before(start) {
		c.Before = at.Add(2 * day)
	}
	return nil
}

type page struct {
	DataPoints    []json.RawMessage `json:"dataPoints"`
	NextPageToken string            `json:"nextPageToken"`
}

// read stores every point of the data type from from until until, or on
// from when until is zero, a page at a time.
//
// The API cuts a page off at 5,000 points, whatever pageSize asks for, and its
// token may go on past the points it cut. So after a page that isn't the last,
// read asks again for the points up to the page's earliest instead, as the API
// lists the newest first. Sessions and days keep to the tokens: they never
// fill a page that far, and overlapping sessions have no single order in time.
func (a *api) read(ctx context.Context, run *connections.Run, t dataType, from, until time.Time) error {
	query := url.Values{"pageSize": {pageSize(t)}, "filter": {filter(t, from, until)}}
	for {
		p, err := a.list(ctx, t, query)
		if err != nil {
			return err
		}
		records := make([]actions.RawInput, 0, len(p.DataPoints))
		for _, point := range p.DataPoints {
			record, err := rawRecord(t, point)
			if err != nil {
				return err
			}
			records = append(records, record)
		}
		if _, err := run.Store(ctx, records); err != nil {
			return err
		}
		if p.NextPageToken == "" {
			return nil
		}
		if next, ok := rest(t, records); ok && (until.IsZero() || next.Before(until)) {
			until = next
			query.Set("filter", filter(t, from, until))
			query.Del("pageToken")
			continue
		}
		query.Set("pageToken", p.NextPageToken)
	}
}

// rest is where to end the filter for the points after a page listed newest
// first: just past its earliest, whose second is read again as a filter's
// times are whole seconds. It has none for a page that must go on by token.
func rest(t dataType, page []actions.RawInput) (time.Time, bool) {
	if (t.Shape != interval && t.Shape != sample) || len(page) == 0 {
		return time.Time{}, false
	}
	for i, record := range page {
		if record.RecordedAt == nil || i > 0 && record.RecordedAt.After(*page[i-1].RecordedAt) {
			return time.Time{}, false
		}
	}
	return page[len(page)-1].RecordedAt.Truncate(time.Second).Add(time.Second), true
}

func (a *api) list(ctx context.Context, t dataType, query url.Values) (page, error) {
	var p page
	select {
	case <-a.stop:
		return p, connections.ErrStopped
	default:
	}
	version := "v4"
	if slices.Contains(beta, t.Name) {
		version = "v4beta"
	}
	err := a.get(ctx, "/"+version+"/users/me/dataTypes/"+t.Name+"/dataPoints", query, &p)
	return p, err
}

// Sessions come at most 25 a page; other points 10,000.
func pageSize(t dataType) string {
	if t.Shape == sleepSession || t.Shape == exerciseSession {
		return "25"
	}
	return "10000"
}

// filter is the list request's filter (AIP-160) for points from from until
// until, either of which may be zero to leave that end open. A filter names
// the data type in snake case, unlike the URL and the point's own field
// (developers.google.com/health/filters).
func filter(t dataType, from, until time.Time) string {
	var field, layout string
	switch t.Shape {
	case interval:
		field, layout = Kind(t.Name)+".interval.start_time", time.RFC3339
	case sample:
		field, layout = Kind(t.Name)+".sample_time.physical_time", time.RFC3339
	case daily:
		field, layout = Kind(t.Name)+".date", time.DateOnly
	case sleepSession:
		field, layout = "sleep.interval.end_time", time.RFC3339
	case exerciseSession:
		field, layout = "exercise.interval.civil_start_time", "2006-01-02T15:04:05"
	}
	var terms []string
	if !from.IsZero() {
		terms = append(terms, fmt.Sprintf("%s >= %q", field, from.UTC().Format(layout)))
	}
	if !until.IsZero() {
		terms = append(terms, fmt.Sprintf("%s < %q", field, until.UTC().Format(layout)))
	}
	return strings.Join(terms, " AND ")
}

// point is the parts of a data point the store keys and places it by.
type point struct {
	Name       string          `json:"name"`
	DataSource json.RawMessage `json:"dataSource"`
}

type observed struct {
	Interval *struct {
		StartTime time.Time `json:"startTime"`
		EndTime   time.Time `json:"endTime"`
	} `json:"interval"`
	SampleTime *struct {
		PhysicalTime time.Time `json:"physicalTime"`
	} `json:"sampleTime"`
	Date *struct {
		Year  int `json:"year"`
		Month int `json:"month"`
		Day   int `json:"day"`
	} `json:"date"`
	Metadata struct {
		SensorType string `json:"sensorType"`
	} `json:"metadata"`
}

func (o observed) time() (time.Time, bool) {
	switch {
	case o.Interval != nil && !o.Interval.StartTime.IsZero():
		return o.Interval.StartTime.UTC(), true
	case o.SampleTime != nil && !o.SampleTime.PhysicalTime.IsZero():
		return o.SampleTime.PhysicalTime.UTC(), true
	case o.Date != nil && o.Date.Year > 0:
		return time.Date(o.Date.Year, time.Month(o.Date.Month), o.Date.Day, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}

// key is what tells the point apart from others of its data source when it
// has no id: its time, its end for an interval, and its sensor when it names
// one, as a device's sensors are read at the same time.
func (o observed) key() string {
	switch {
	case o.Interval != nil:
		return o.Interval.StartTime.UTC().Format(time.RFC3339Nano) + "/" + o.Interval.EndTime.UTC().Format(time.RFC3339Nano)
	case o.SampleTime != nil:
		at := o.SampleTime.PhysicalTime.UTC().Format(time.RFC3339Nano)
		if o.Metadata.SensorType != "" {
			at += "/" + o.Metadata.SensorType
		}
		return at
	case o.Date != nil:
		return fmt.Sprintf("%04d-%02d-%02d", o.Date.Year, o.Date.Month, o.Date.Day)
	}
	return ""
}

func observation(t dataType, raw json.RawMessage) (observed, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return observed{}, err
	}
	var o observed
	if body, ok := fields[t.Field]; ok {
		if err := json.Unmarshal(body, &o); err != nil {
			return observed{}, err
		}
	}
	return o, nil
}

func pointTime(t dataType, raw json.RawMessage) (time.Time, bool) {
	o, err := observation(t, raw)
	if err != nil {
		return time.Time{}, false
	}
	return o.time()
}

// rawRecord is a data point as the raw store keeps it: its kind the data
// type in snake case, its ID the point's own when the API names it, else
// its time and a hash of its data source, its time the start of its
// interval, its sample time or the start of its date, and its payload the
// point as the API returned it.
func rawRecord(t dataType, raw json.RawMessage) (actions.RawInput, error) {
	var p point
	if err := json.Unmarshal(raw, &p); err != nil {
		return actions.RawInput{}, err
	}
	o, err := observation(t, raw)
	if err != nil {
		return actions.RawInput{}, err
	}
	// Some types' points come with a name that lacks its last part, the id.
	id := p.Name[strings.LastIndex(p.Name, "/")+1:]
	if id == "" {
		var source bytes.Buffer
		if len(p.DataSource) > 0 {
			if err := json.Compact(&source, p.DataSource); err != nil {
				return actions.RawInput{}, err
			}
		}
		sum := sha256.Sum256(source.Bytes())
		id = o.key() + "/" + hex.EncodeToString(sum[:8])
	}
	record := actions.RawInput{Kind: Kind(t.Name), ExternalID: id, Payload: raw}
	if at, ok := o.time(); ok {
		record.RecordedAt = &at
	}
	return record, nil
}

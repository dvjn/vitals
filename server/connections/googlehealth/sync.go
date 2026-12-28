package googlehealth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"

	"app/actions"
	"app/connections"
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
}

const day = 24 * time.Hour

// dataTypes is every data type of the granted read scopes that the v4 API
// lists. Each is synced only when its scope was granted.
var dataTypes = []dataType{
	{"steps", "steps", interval, scopeActivity, 30 * day},
	{"distance", "distance", interval, scopeActivity, 30 * day},
	{"active-zone-minutes", "activeZoneMinutes", interval, scopeActivity, 30 * day},
	{"active-minutes", "activeMinutes", interval, scopeActivity, 30 * day},
	{"active-energy-burned", "activeEnergyBurned", interval, scopeActivity, 30 * day},
	{"time-in-heart-rate-zone", "timeInHeartRateZone", interval, scopeActivity, 30 * day},
	{"sedentary-period", "sedentaryPeriod", interval, scopeActivity, 90 * day},
	{"altitude", "altitude", interval, scopeActivity, 90 * day},
	{"swim-lengths-data", "swimLengthsData", interval, scopeActivity, 365 * day},
	{"vo2-max", "vo2Max", sample, scopeActivity, 365 * day},
	{"run-vo2-max", "runVo2Max", sample, scopeActivity, 365 * day},
	{"daily-vo2-max", "dailyVo2Max", daily, scopeActivity, 365 * day},
	{"exercise", "exercise", exerciseSession, scopeActivity, 90 * day},
	{"heart-rate", "heartRate", sample, scopeMetrics, 3 * day},
	{"heart-rate-variability", "heartRateVariability", sample, scopeMetrics, 90 * day},
	{"oxygen-saturation", "oxygenSaturation", sample, scopeMetrics, 30 * day},
	{"respiratory-rate-sleep-summary", "respiratoryRateSleepSummary", sample, scopeMetrics, 365 * day},
	{"weight", "weight", sample, scopeMetrics, 365 * day},
	{"body-fat", "bodyFat", sample, scopeMetrics, 365 * day},
	{"height", "height", sample, scopeMetrics, 365 * day},
	{"core-body-temperature", "coreBodyTemperature", sample, scopeMetrics, 365 * day},
	{"blood-glucose", "bloodGlucose", sample, scopeMetrics, 365 * day},
	{"daily-resting-heart-rate", "dailyRestingHeartRate", daily, scopeMetrics, 365 * day},
	{"daily-heart-rate-variability", "dailyHeartRateVariability", daily, scopeMetrics, 365 * day},
	{"daily-heart-rate-zones", "dailyHeartRateZones", daily, scopeMetrics, 365 * day},
	{"daily-oxygen-saturation", "dailyOxygenSaturation", daily, scopeMetrics, 365 * day},
	{"daily-respiratory-rate", "dailyRespiratoryRate", daily, scopeMetrics, 365 * day},
	{"daily-sleep-temperature-derivations", "dailySleepTemperatureDerivations", daily, scopeMetrics, 365 * day},
	{"sleep", "sleep", sleepSession, scopeSleep, 90 * day},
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
// stopped, until the run's deadline.
func (Provider) Sync(ctx context.Context, run *connections.Run) (bool, error) {
	a := newAPI(ctx, run.Tokens)
	granted := strings.Fields(run.Connection.Scopes)
	now := date.Now(ctx)
	var types []dataType
	for _, t := range dataTypes {
		if slices.Contains(granted, t.Scope) {
			types = append(types, t)
		}
	}

	var failed []failure
	// fail keeps a data type's failure and goes on with the others, unless
	// the failure stops them all.
	fail := func(t dataType, err error) error {
		if errors.Is(err, connections.ErrNotLinked) || errors.Is(err, connections.ErrRelink) ||
			errors.Is(err, connections.ErrNotEnabled) || ctx.Err() != nil {
			return err
		}
		slog.WarnContext(ctx, "google health data type not synced", "connection", run.Connection.ID, "data_type", t.Name, "error", err)
		failed = append(failed, failure{t, err})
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

	more := false
	for _, t := range types {
		c := cursors[t.Name]
		for c != nil && !c.Done {
			if !date.Now(ctx).Before(run.Deadline) {
				more = true
				break
			}
			if err := a.backfill(ctx, run, t, c); err != nil {
				if err := fail(t, err); err != nil {
					return false, err
				}
				break
			}
			if err := run.SaveCursor(ctx, t.Name, c); err != nil {
				return false, err
			}
		}
	}
	switch len(failed) {
	case 0:
		return more, nil
	case len(types):
		return false, errors.New(describe(failed))
	}
	// A failed type waits for the next sync rather than asking for a run of
	// its own, so one the API always refuses doesn't keep runs coming.
	return more, &connections.Incomplete{Message: "Some data didn't sync: " + describe(failed)}
}

// failure is a data type a run couldn't read, and why.
type failure struct {
	Type dataType
	Err  error
}

// longestReason is how much of a reason the person is shown.
const longestReason = 200

// describe names the data types that failed, those with the same reason
// together, each reason once.
func describe(failed []failure) string {
	var reasons []string
	names := map[string][]string{}
	for _, f := range failed {
		reason := f.Err.Error()
		if r, ok := errors.AsType[*refusal](f.Err); ok {
			reason = fmt.Sprintf("Google Health answered %d, %s", r.Status, r.Message)
		}
		// A reason that quotes its own data type is the same reason for all.
		for _, name := range []string{Kind(f.Type.Name), f.Type.Name, f.Type.Field} {
			if strings.ContainsAny(name, "_-") || name != strings.ToLower(name) {
				reason = strings.ReplaceAll(reason, name, "…")
			}
		}
		if r := []rune(reason); len(r) > longestReason {
			reason = string(r[:longestReason]) + "…"
		}
		if _, seen := names[reason]; !seen {
			reasons = append(reasons, reason)
		}
		names[reason] = append(names[reason], strings.ReplaceAll(f.Type.Name, "-", " "))
	}
	parts := make([]string, len(reasons))
	for i, reason := range reasons {
		parts[i] = strings.Join(names[reason], ", ") + " (" + reason + ")"
	}
	return strings.Join(parts, "; ")
}

// backfill reads the window of history before the cursor, then moves the
// cursor past it to the next point the API holds, skipping the time between
// that has none, or marks it done when there is none.
func (a *api) backfill(ctx context.Context, run *connections.Run, t dataType, c *cursor) error {
	start := c.Before.Add(-t.Window)
	if err := a.read(ctx, run, t, start, c.Before); err != nil {
		return err
	}
	older, err := a.list(ctx, t, url.Values{"pageSize": {"1"}, "filter": {filter(t, time.Time{}, start)}})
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
		query.Set("pageToken", p.NextPageToken)
	}
}

func (a *api) list(ctx context.Context, t dataType, query url.Values) (page, error) {
	var p page
	err := a.get(ctx, "/v4/users/me/dataTypes/"+t.Name+"/dataPoints", query, &p)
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
// has no name: its time, and its end for an interval.
func (o observed) key() string {
	switch {
	case o.Interval != nil:
		return o.Interval.StartTime.UTC().Format(time.RFC3339Nano) + "/" + o.Interval.EndTime.UTC().Format(time.RFC3339Nano)
	case o.SampleTime != nil:
		return o.SampleTime.PhysicalTime.UTC().Format(time.RFC3339Nano)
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
	id := path.Base(p.Name)
	if p.Name == "" {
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

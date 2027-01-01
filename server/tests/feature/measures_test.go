package feature_test

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/activities"
	"app/database/factories"
	"app/jobs"
	"app/measures"
	"app/stopping"
	"app/tests"
)

func phoneRow(kind, id, origin, start, end string, fields map[string]any) rawRow {
	payload := map[string]any{
		"startTime": start, "endTime": end, "endZoneOffset": "+00:00",
		"metadata": map[string]any{"dataOrigin": map[string]any{"packageName": origin}},
	}
	for name, value := range fields {
		payload[name] = value
	}
	return rawRow{kind: kind, id: id, at: start, payload: payload}
}

func phoneSteps(at, origin string, count int) rawRow {
	return phoneRow("steps", origin+"@"+at, origin, at, at, map[string]any{"count": count})
}

// phoneSleep is light until the middle, awake for half an hour, then deep.
func phoneSleep(id, start, end, middle string) rawRow {
	at, _ := time.Parse(time.RFC3339, middle)
	woken := at.Add(30 * time.Minute).Format(time.RFC3339)
	stage := func(name, start, end string) map[string]any {
		return map[string]any{"stageName": name, "startTime": start, "endTime": end}
	}
	return phoneRow("sleep_session", id, "com.example.band", start, end, map[string]any{
		"stages": []any{stage("light", start, middle), stage("awake", middle, woken), stage("deep", woken, end)},
	})
}

func phoneExercise(id, origin, sport, start, end string) rawRow {
	return phoneRow("exercise_session", id, origin, start, end, map[string]any{"exerciseTypeName": sport})
}

func day(text string) time.Time {
	at, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return at
}

func dailyOf(t *testing.T, client *laraveltest.Client, userID int64, measure, first, last string) map[string]measures.Total {
	t.Helper()
	days, err := measures.Daily(client.Context(), userID, measures.Find(measure), day(first), day(last), measures.Only{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]measures.Total{}
	for _, d := range days {
		out[d.Date] = d.Totals[0]
	}
	return out
}

func countOf(t *testing.T, client *laraveltest.Client, query string, args ...any) int64 {
	t.Helper()
	n, err := db.SelectOne[int64](client.Context(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAMeasureHasOneUnitWhicheverSourceItCameFrom(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneRow("distance", "d", "com.example.band", "2026-03-01T08:00:00Z", "2026-03-01T08:01:00Z", map[string]any{"distance": map[string]any{"meters": 50}}),
		phoneRow("heart_rate", "h", "com.example.band", "2026-03-01T08:00:00Z", "2026-03-01T08:01:00Z", map[string]any{"samples": []any{
			map[string]any{"time": "2026-03-01T08:00:00Z", "beatsPerMinute": 60},
			map[string]any{"time": "2026-03-01T08:00:30Z", "beatsPerMinute": 70},
		}}))
	storeRowsFrom(t, client, user.ID, "google_health",
		rawRow{kind: "distance", at: "2026-03-02T08:00:00Z", payload: map[string]any{"distance": map[string]any{"millimeters": "70000"}}},
		rawRow{kind: "weight", at: "2026-03-02T08:00:00Z", payload: map[string]any{"weight": map[string]any{"weightGrams": 71500}}})
	storeRows(t, client, user.ID,
		rawRow{kind: "fit.daily_activity_metrics", at: "2026-03-03T00:00:00Z", payload: map[string]any{"Distance (m)": "90.5", "Step count": ""}})

	distance := dailyOf(t, client, user.ID, "distance", "2026-03-01", "2026-03-03")
	if distance["2026-03-01"].Sum != 50 || distance["2026-03-02"].Sum != 70 || distance["2026-03-03"].Sum != 90.5 {
		t.Fatalf("distance = %+v", distance)
	}
	if weight := dailyOf(t, client, user.ID, "weight", "2026-03-02", "2026-03-02"); weight["2026-03-02"].Sum != 71.5 {
		t.Fatalf("weight = %+v", weight)
	}
	if hr := dailyOf(t, client, user.ID, "heart_rate", "2026-03-01", "2026-03-01")["2026-03-01"]; hr.Count != 2 || hr.Value(measures.Avg) != 65 || hr.Max != 70 {
		t.Fatalf("heart rate = %+v", hr)
	}
	if steps := dailyOf(t, client, user.ID, "steps", "2026-03-01", "2026-03-03"); len(steps) != 0 {
		t.Fatalf("steps = %+v", steps)
	}
}

func TestSpeedAndCadenceAreInOneUnit(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	sample := func(at string, speed float64) map[string]any {
		return map[string]any{"time": at, "speed": map[string]any{"metersPerSecond": speed}}
	}
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneRow("speed", "s", "com.example.band", "2026-03-01T08:00:00Z", "2026-03-01T08:02:00Z", map[string]any{
			"samples": []any{sample("2026-03-01T08:00:00Z", 2), sample("2026-03-01T08:01:00Z", 3)},
		}))
	storeRowsFrom(t, client, user.ID, "google_health",
		rawRow{kind: "speed", at: "2026-03-02T08:00:00Z", payload: map[string]any{"speed": map[string]any{"millimetersPerSecond": "3250"}}},
		rawRow{kind: "step_cadence", at: "2026-03-02T08:00:00Z", payload: map[string]any{"stepCadence": map[string]any{"stepsPerMinute": "172"}}})
	storeRows(t, client, user.ID,
		rawRow{kind: "health.speed", at: "2026-03-03T08:00:00Z", payload: map[string]any{"data source": "Band", "speed": "9"}},
		rawRow{kind: "fit.speed", at: "2026-03-04T08:00:00Z", payload: map[string]any{"fitValue": []any{map[string]any{"value": map[string]any{"fpVal": 1.5}}}}})

	speed := dailyOf(t, client, user.ID, "speed", "2026-03-01", "2026-03-04")
	for date, want := range map[string]float64{"2026-03-01": 2.5, "2026-03-02": 3.25, "2026-03-03": 2.5, "2026-03-04": 1.5} {
		if got := speed[date]; got.Count == 0 || math.Abs(got.Value(measures.Avg)-want) > 1e-9 {
			t.Errorf("speed on %s = %+v, want %v", date, got, want)
		}
	}
	if cadence := dailyOf(t, client, user.ID, "cadence", "2026-03-02", "2026-03-02")["2026-03-02"]; cadence.Count != 1 || cadence.Sum != 172 {
		t.Errorf("cadence = %+v", cadence)
	}

	// A history stored before these were measures has them all read.
	read := countOf(t, client, `select count(*) from measure_totals where measure in ('speed', 'cadence')`)
	for _, query := range []string{`update measure_builds set version = 4`, `delete from measure_totals`} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := jobs.QueueMeasures(client.Context()); err != nil {
		t.Fatal(err)
	}
	if n := countOf(t, client, `select count(*) from measure_totals where measure in ('speed', 'cadence')`); n != read || n == 0 {
		t.Errorf("%d totals read after the upgrade, want %d", n, read)
	}

	from := day("2026-03-01").Add(8 * time.Hour)
	minutes, err := measures.Between(client.Context(), user.ID, measures.Find("speed"),
		[]time.Time{from, from.Add(time.Minute), from.Add(2 * time.Minute)}, measures.Only{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(minutes[0]) != 1 || minutes[0][0].Sum != 2 || len(minutes[1]) != 1 || minutes[1][0].Sum != 3 {
		t.Errorf("minutes = %+v", minutes)
	}
}

func TestTotalsFollowRevisionsAndDeletions(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	row := func(at, count string) rawRow {
		return rawRow{kind: "health.steps", id: "one", at: at, payload: map[string]any{"data source": "Band", "steps": count}}
	}
	storeRows(t, client, user.ID, steps("2026-03-01T08:01:00Z", "Band", "10"), row("2026-03-01T08:00:00Z", "100"))
	storeRows(t, client, user.ID, row("2026-03-01T08:00:00Z", "150"))
	if got := dailyOf(t, client, user.ID, "steps", "2026-03-01", "2026-03-02"); got["2026-03-01"].Sum != 160 || got["2026-03-01"].Count != 2 {
		t.Fatalf("after a revision: %+v", got)
	}
	// Moved to another day.
	storeRows(t, client, user.ID, row("2026-03-02T08:00:00Z", "151"))
	if got := dailyOf(t, client, user.ID, "steps", "2026-03-01", "2026-03-02"); got["2026-03-01"].Sum != 10 || got["2026-03-02"].Sum != 151 {
		t.Fatalf("after a move: %+v", got)
	}
	gone := row("2026-03-02T08:00:00Z", "150")
	gone.deleted = true
	storeRows(t, client, user.ID, gone)
	if got := dailyOf(t, client, user.ID, "steps", "2026-03-01", "2026-03-02"); len(got) != 1 {
		t.Fatalf("after a deletion: %+v", got)
	}
	held, err := measures.Inventory(client.Context(), user.ID)
	if err != nil || len(held) != 1 || held[0].Records != 1 || *held[0].First != "2026-03-01" || *held[0].Last != "2026-03-01" {
		t.Fatalf("held = %+v, %v", held, err)
	}
}

func TestADayIsReadFromTheOneOriginWithTheMost(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneSteps("2026-03-01T08:00:00Z", "com.example.band", 100),
		phoneSteps("2026-03-01T08:00:00Z", "com.example.phone", 80),
		phoneSteps("2026-03-02T08:00:00Z", "com.example.phone", 90))
	storeRows(t, client, user.ID, steps("2026-03-01T08:00:00Z", "Band", "99"))

	got := dailyOf(t, client, user.ID, "steps", "2026-03-01", "2026-03-02")
	if got["2026-03-01"].Sum != 100 || got["2026-03-01"].Origin != "com.example.band" || got["2026-03-02"].Origin != "com.example.phone" {
		t.Fatalf("got %+v", got)
	}
}

func TestADatedValueKeepsItsDateInEveryTimezone(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		dailyRow("health.daily_resting_heart_rate", "2026-03-02", "beats per minute", "55"),
		steps("2026-03-02T02:00:00Z", "Band", "7"))

	loc, err := time.LoadLocation("Pacific/Honolulu")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 3, 1, 0, 0, 0, 0, loc)
	for measure, want := range map[string]string{"resting_heart_rate": "2026-03-02", "steps": "2026-03-01"} {
		days, err := measures.Daily(client.Context(), user.ID, measures.Find(measure), first, first.AddDate(0, 0, 1), measures.Only{})
		if err != nil || len(days) != 1 || days[0].Date != want {
			t.Errorf("%s: %+v, %v", measure, days, err)
		}
	}
}

func TestRecordsOfOneWorkoutAreLinkedAndNoneIsLost(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeActivityFile(t, client, user.ID, "aaaa000000000000000000000000000000000000000000000000000000000000", 5000, false)
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneExercise("band", "com.fitbit.FitbitMobile", "running", "2024-03-01T06:00:10Z", "2024-03-01T06:31:00Z"),
		phoneExercise("one", "com.example.app", "running", "2024-03-01T06:00:00Z", "2024-03-01T06:30:00Z"),
		phoneExercise("two", "com.example.app", "running", "2024-03-01T06:00:21Z", "2024-03-01T06:30:00Z"),
		// A walk that began as the run ended is its own.
		phoneExercise("walk", "com.example.app", "walking", "2024-03-01T06:29:00Z", "2024-03-01T06:45:00Z"))

	all, err := measures.Sessions(client.Context(), user.ID, measures.Workout, day("2024-03-01"), day("2024-03-02"))
	if err != nil || len(all) != 2 {
		t.Fatalf("all = %+v, %v", all, err)
	}
	run := all[1]
	if all[0].Sport != "walking" || run.Kind != "activity_file" || len(run.Copies) != 3 || run.Copies[0].Origin != "com.fitbit.FitbitMobile" {
		t.Fatalf("run = %+v", run)
	}
}

// fitSession is a Google Fit session as a Takeout holds it, of a walk with
// pauses unless the activity says otherwise.
func fitSession(id, activity, start, end string, fields map[string]any) rawRow {
	payload := map[string]any{
		"fitnessActivity": activity, "startTime": start, "endTime": end, "duration": "1500.250s",
		"segment": []any{map[string]any{"fitnessActivity": activity, "startTime": start, "endTime": end}},
		"aggregate": []any{
			map[string]any{"metricName": "com.google.calories.expended", "floatValue": 120.5},
			map[string]any{"metricName": "com.google.active_minutes", "intValue": 25},
			map[string]any{"metricName": "com.google.distance.delta", "floatValue": 2100.5},
			map[string]any{"metricName": "com.google.speed.summary", "floatValue": 1.4},
			map[string]any{"metricName": "com.google.step_count.delta", "intValue": 2800},
			map[string]any{"metricName": "com.google.heart_minutes.summary", "floatValue": 20},
		},
		"application": map[string]any{"packageName": "com.example.fit"},
	}
	for name, value := range fields {
		payload[name] = value
	}
	return rawRow{kind: "fit.session", id: id, at: start, payload: payload}
}

// fitFile is the activity file of a Fit session, its track beginning when
// given rather than when the session does.
func fitFile(id, name, start string, seconds float64) rawRow {
	return rawRow{kind: "activity_file", id: id, at: start, payload: map[string]any{
		"file":    map[string]any{"sha256": id, "name": name, "format": "tcx"},
		"summary": map[string]any{"sport": "walking", "start_time": start, "elapsed_seconds": seconds, "timer_seconds": 1500, "distance_m": 2100},
	}}
}

func TestAFitSessionIsAWorkoutWithItsNumbers(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		fitSession("walk", "walking", "2024-03-01T06:00:00.500Z", "2024-03-01T06:30:00Z", nil),
		fitSession("game", "football.soccer", "2024-03-02T06:00:00Z", "2024-03-02T07:00:00Z", map[string]any{"name": "Sunday game", "aggregate": []any{}}))

	all, err := measures.Sessions(client.Context(), user.ID, measures.Workout, day("2024-03-01"), day("2024-03-03"))
	if err != nil || len(all) != 2 {
		t.Fatalf("all = %+v, %v", all, err)
	}
	if game := all[0]; game.Title != "Sunday game" || measures.SportName(game.Sport) != "football soccer" || game.DistanceMeters != nil || game.Steps != nil {
		t.Errorf("game = %+v", game)
	}
	walk := all[1]
	if walk.Sport != "walking" || walk.Origin != "com.example.fit" || walk.End.Sub(walk.Start) != 30*time.Minute-500*time.Millisecond ||
		*walk.MovingSeconds != 1500.25 || *walk.DistanceMeters != 2100.5 || *walk.EnergyKcal != 120.5 || *walk.Steps != 2800 || walk.AvgHeartRate != nil {
		t.Errorf("walk = %+v", walk)
	}
}

func TestFitSessionsThatArentExerciseAreLeftOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	for i, activity := range []string{"sleep", "sleep.light", "still", "in_vehicle", "tilting", "elevator", "escalator", "unknown"} {
		start := day("2024-03-01").AddDate(0, 0, i)
		storeRows(t, client, user.ID, fitSession(activity, activity, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), nil))
	}
	if n := countOf(t, client, `select count(*) from recorded_sessions`); n != 0 {
		t.Fatalf("%d read", n)
	}
}

func TestAFitSessionIsACopyOfItsFile(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		// Its track begins hours before the session it's named by.
		fitFile("early", "2024-03-02T11_30_00.5+05_30_PT25M0.25S_Walking.tcx", "2024-03-02T01:00:00Z", 19800),
		fitSession("walk", "walking", "2024-03-02T06:00:00.500Z", "2024-03-02T06:30:00Z", nil),
		// Another source's record of this one shares its time.
		fitSession("ride", "biking", "2024-03-02T09:00:00Z", "2024-03-02T10:00:00Z", nil),
		fitSession("alone", "running", "2024-03-02T12:00:00Z", "2024-03-02T12:30:00Z", nil))
	storeRowsFrom(t, client, user.ID, "google_health",
		googleRow("exercise", "band", "exercise", "2024-03-02T09:00:00Z", "2024-03-02T10:01:00Z", map[string]any{"exerciseType": "BIKING",
			"metricsSummary": map[string]any{"distanceMillimeters": 9000000}}))

	all, err := measures.Sessions(client.Context(), user.ID, measures.Workout, day("2024-03-02"), day("2024-03-03"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, o := range all {
		got[o.ExternalID] = nil
		for _, c := range o.Copies {
			got[o.ExternalID] = append(got[o.ExternalID], c.ExternalID)
		}
	}
	if want := map[string][]string{"early": {"walk"}, "band": {"ride"}, "alone": nil}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

// workoutsOn is the workouts with a moment on a day: when each began, how long
// it took and how many copies it has, by its record's id at the source.
func workoutsOn(t *testing.T, client *laraveltest.Client, userID int64, date string) map[string]string {
	t.Helper()
	all, err := measures.Sessions(client.Context(), userID, measures.Workout, day(date), day(date).AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, o := range all {
		out[o.ExternalID] = fmt.Sprintf("%s %s %d", o.Start.UTC().Format(time.DateTime), o.End.Sub(o.Start), len(o.Copies))
	}
	return out
}

func TestAFitFileTakesItsSessionsTimes(t *testing.T) {
	walk := fitSession("walk", "walking", "2024-03-09T06:00:00Z", "2024-03-09T06:30:00Z", nil)
	for name, trackStart := range map[string]string{
		"hours before": "2024-03-09T01:00:00Z", "the day before": "2024-03-08T20:00:00Z", "days before": "2024-03-04T06:00:00Z",
	} {
		start, _ := time.Parse(time.RFC3339, trackStart)
		file := fitFile("file", "2024-03-09T11_30_00+05_30_PT25M0.25S_Walking.tcx", trackStart, day("2024-03-09").Add(6*time.Hour+30*time.Minute).Sub(start).Seconds())
		for order, rows := range map[string][]rawRow{"file first": {file, walk}, "session first": {walk, file}} {
			t.Run(name+", "+order, func(t *testing.T) {
				client := tests.New(t)
				user := client.Create(factories.User)
				for _, row := range rows {
					storeRows(t, client, user.ID, row)
				}
				for d := day("2024-03-01"); d.Before(day("2024-03-15")); d = d.AddDate(0, 0, 1) {
					want := map[string]string{}
					if d.Equal(day("2024-03-09")) {
						want["file"] = "2024-03-09 06:00:00 30m0s 1"
					}
					if got := workoutsOn(t, client, user.ID, d.Format(time.DateOnly)); !reflect.DeepEqual(got, want) {
						t.Errorf("%s = %v", d.Format(time.DateOnly), got)
					}
				}
				recent, err := activities.Recent(client.Context(), user.ID, 5)
				if err != nil || len(recent) != 1 {
					t.Fatalf("recent = %+v, %v", recent, err)
				}
				if a := recent[0]; a.ID != "file" || a.Name != "Walking" || !a.StartTime.Equal(day("2024-03-09").Add(6*time.Hour)) ||
					*a.ElapsedSeconds != 1800 || *a.TimerSeconds != 1500 || *a.DistanceMeters != 2100 {
					t.Errorf("recent = %+v", a)
				}

				// Without its session, the file is all there is to go by.
				walk := walk
				walk.deleted = true
				storeRows(t, client, user.ID, walk)
				recent, err = activities.Recent(client.Context(), user.ID, 5)
				if err != nil || len(recent) != 1 || !recent[0].StartTime.Equal(start) {
					t.Errorf("without the session = %+v, %v", recent, err)
				}
			})
		}
	}
}

func TestOnlyAFitFileWithASessionTakesItsTimes(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		fitFile("alone", "2024-03-02T06_00_00+00_00_PT25M_Walking.tcx", "2024-03-02T01:00:00Z", 19800),
		fitFile("other", "Morning_Walk.tcx", "2024-03-04T01:00:00Z", 19800),
		fitSession("walk", "walking", "2024-03-04T06:00:00Z", "2024-03-04T06:30:00Z", nil))
	storeRowsFrom(t, client, user.ID, "strava",
		fitFile("strava", "2024-03-06T06_00_00+00_00_PT25M_Walking.tcx", "2024-03-06T01:00:00Z", 19800))
	storeRows(t, client, user.ID, fitSession("same", "walking", "2024-03-06T06:00:00Z", "2024-03-06T06:30:00Z", nil))

	for date, want := range map[string]map[string]string{
		"2024-03-02": {"alone": "2024-03-02 01:00:00 5h30m0s 0"},
		"2024-03-04": {"other": "2024-03-04 01:00:00 5h30m0s 0", "walk": "2024-03-04 06:00:00 30m0s 0"},
		"2024-03-06": {"strava": "2024-03-06 01:00:00 5h30m0s 1"},
	} {
		if got := workoutsOn(t, client, user.ID, date); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v", date, got)
		}
	}
}

func TestALongTrackDoesntJoinTwoWorkouts(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		// Its track holds the run before it, for most of its time.
		fitFile("walk-file", "2024-03-02T08_00_00+00_00_PT25M_Walking.tcx", "2024-03-02T06:30:00Z", 7200),
		fitSession("walk", "walking", "2024-03-02T08:00:00Z", "2024-03-02T08:30:00Z", nil),
		fitSession("run", "running", "2024-03-02T06:30:00Z", "2024-03-02T07:50:00Z", nil))
	// The walk again, which the whole track would be too long to match.
	storeRowsFrom(t, client, user.ID, "google_health",
		googleRow("exercise", "band", "exercise", "2024-03-02T08:00:00Z", "2024-03-02T08:31:00Z", map[string]any{"exerciseType": "WALKING"}))

	want := map[string]string{"walk-file": "2024-03-02 08:00:00 30m0s 2", "run": "2024-03-02 06:30:00 1h20m0s 0"}
	if got := workoutsOn(t, client, user.ID, "2024-03-02"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestANewVersionReadsOnlyTheKindsItChanged(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		fitSession("walk", "walking", "2024-03-01T06:00:00Z", "2024-03-01T06:30:00Z", nil),
		fitSession("run", "running", "2024-03-05T06:00:00Z", "2024-03-05T06:30:00Z", nil),
		steps("2024-03-01T08:00:00Z", "Band", "10"), steps("2024-03-02T08:00:00Z", "Band", "20"))
	// As the version before left them, with a day of its own rebuild unread.
	for _, query := range []string{
		`update measure_builds set version = 3`, `delete from recorded_sessions`, `delete from measure_totals`,
		`insert into stale_days (user_id, source, kind, day, rebuild) select id, 'google-takeout', 'health.steps', '2024-03-02', true from users`,
	} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := jobs.QueueMeasures(client.Context()); err != nil {
		t.Fatal(err)
	}
	if n := countOf(t, client, `select count(*) from recorded_sessions`); n != 2 {
		t.Errorf("%d workouts read", n)
	}
	// Only the day left unread is, of a kind that didn't change.
	if got := dailyOf(t, client, user.ID, "steps", "2024-03-01", "2024-03-02"); len(got) != 1 || got["2024-03-02"].Sum != 20 {
		t.Errorf("steps = %+v", got)
	}
	if people, err := measures.Waiting(client.Context()); err != nil || len(people) != 0 {
		t.Errorf("waiting = %v, %v", people, err)
	}
}

func googleRow(kind, id, field, start, end string, fields map[string]any) rawRow {
	fields["interval"] = map[string]any{"startTime": start, "endTime": end}
	return rawRow{kind: kind, id: id, at: start, payload: map[string]any{field: fields}}
}

func googleSleep(id, start, end, asleep string) rawRow {
	return googleRow("sleep", id, "sleep", start, end, map[string]any{"summary": map[string]any{
		"minutesAsleep": asleep, "stagesSummary": []any{map[string]any{"type": "LIGHT", "minutes": asleep}}}})
}

func TestANightOneSourceHoldsInPartsIsCountedOnce(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRowsFrom(t, client, user.ID, "google_health",
		googleSleep("first", "2026-03-01T22:00:00Z", "2026-03-02T01:00:00Z", "170"),
		googleSleep("second", "2026-03-02T02:30:00Z", "2026-03-02T04:30:00Z", "110"),
		googleSleep("early", "2026-03-02T21:00:00Z", "2026-03-02T22:00:00Z", "55"))
	storeRows(t, client, user.ID,
		sleep("whole", "STAGES", "2026-03-01T22:00:00Z", "2026-03-02T04:30:00Z", "280"),
		// Only an hour of this night is held by the other source.
		sleep("long", "STAGES", "2026-03-02T21:00:00Z", "2026-03-03T05:00:00Z", "400"),
		sleep("nap", "CLASSIC", "2026-03-03T10:00:00Z", "2026-03-03T10:30:00Z", "30"))

	found := func(from, to string) map[string][]string {
		all, err := measures.Sessions(client.Context(), user.ID, measures.Sleep, day(from), day(to))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]string{}
		for _, o := range all {
			out[o.ExternalID] = []string{}
			for _, c := range o.Copies {
				out[o.ExternalID] = append(out[o.ExternalID], c.ExternalID)
			}
		}
		return out
	}
	want := map[string][]string{"first": {"whole"}, "second": {}, "early": {}, "long": {}, "nap": {}}
	if got := found("2026-03-01", "2026-03-04"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	// A day read alone finds the same.
	for _, d := range []string{"2026-03-01", "2026-03-02", "2026-03-03"} {
		for id, copies := range found(d, day(d).AddDate(0, 0, 1).Format(time.DateOnly)) {
			if !slices.Equal(copies, want[id]) {
				t.Errorf("on %s, %s has %v", d, id, copies)
			}
		}
	}
}

func TestAWorkoutIsLedByACopyWithItsDistanceUnlessThatLosesSomething(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	exercise := func(id, start, end string, fields map[string]any) rawRow {
		fields["exercise_id"], fields["exercise_start"], fields["exercise_end"], fields["activity_name"] = id, start, end, "Run"
		return rawRow{kind: "health.user_exercises", id: id, at: start, payload: fields}
	}
	google := func(id, start, end string) rawRow {
		return googleRow("exercise", id, "exercise", start, end, map[string]any{"exerciseType": "RUNNING", "activeDuration": "1700s",
			"metricsSummary": map[string]any{"distanceMillimeters": 5000000}})
	}
	storeRows(t, client, user.ID,
		exercise("bare", "2026-03-01T08:00:00Z", "2026-03-01T08:30:00Z", map[string]any{"tracker_total_distance_mm": "0"}),
		exercise("heart", "2026-03-02T08:00:00Z", "2026-03-02T08:30:00Z", map[string]any{"tracker_avg_heart_rate": "140"}),
		exercise("far", "2026-03-03T08:00:00Z", "2026-03-03T08:30:00Z", map[string]any{"tracker_total_distance_mm": "4900000"}))
	storeRowsFrom(t, client, user.ID, "google_health",
		google("one", "2026-03-01T08:00:00Z", "2026-03-01T08:30:00Z"),
		google("two", "2026-03-02T08:00:00Z", "2026-03-02T08:30:00Z"),
		google("three", "2026-03-03T08:00:00Z", "2026-03-03T08:30:00Z"))

	all, err := measures.Sessions(client.Context(), user.ID, measures.Workout, day("2026-03-01"), day("2026-03-04"))
	if err != nil || len(all) != 3 {
		t.Fatalf("all = %+v, %v", all, err)
	}
	for i, want := range []string{"far", "heart", "one"} {
		if o := all[i]; o.ExternalID != want || len(o.Copies) != 1 {
			t.Errorf("%s leads, not %s: %+v", o.ExternalID, want, o)
		}
	}
	if led := all[2]; *led.DistanceMeters != 5000 || *led.MovingSeconds != 1700 || led.Copies[0].ExternalID != "bare" {
		t.Fatalf("led = %+v", led)
	}
}

func TestStagesStoredAfterTheirSleepAreReadIntoIt(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID, sleep("s", "STAGES", "2026-03-01T22:00:00Z", "2026-03-02T06:00:00Z", "420"))
	// Stages after midnight UTC are parts of a sleep of the day before.
	storeRows(t, client, user.ID, stage("s", "DEEP", "2026-03-02T01:00:00Z", "2026-03-02T01:30:00Z"))

	all, err := measures.Sessions(client.Context(), user.ID, measures.Sleep, day("2026-03-02"), day("2026-03-03"))
	if err != nil || len(all) != 1 || all[0].StageMinutes["deep"] != 30 || *all[0].AsleepMinutes != 420 {
		t.Fatalf("all = %+v, %v", all, err)
	}
}

func TestARebuildReadsHistoryAndGoesOnAfterAStop(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		steps("2026-03-01T08:00:00Z", "Band", "10"), steps("2026-03-02T08:00:00Z", "Band", "20"),
		rawRow{kind: "health.other", at: "2020-01-01T00:00:00Z", payload: map[string]any{"a": 1}})
	// As it is before the first build, with a total no record gives any more.
	for _, query := range []string{
		`delete from measure_builds`, `delete from raw_days`, `delete from measure_totals`,
		`insert into measure_totals select id, 'gone', now(), 'google-takeout', 'health.steps', '', 1, 1, 1, 1 from users`,
	} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}

	stop := make(chan struct{})
	close(stop)
	if err := measures.ReadStale(stopping.With(client.Context(), stop), user.ID, time.Minute); err != nil {
		t.Fatal(err)
	}
	if n := countOf(t, client, `select count(*) from stale_days where rebuild`); n != 3 {
		t.Fatalf("%d days left after a stop", n)
	}
	if n, err := measures.Unread(client.Context(), user.ID); err != nil || n != 3 {
		t.Fatalf("unread = %d, %v", n, err)
	}
	if err := jobs.QueueMeasures(client.Context()); err != nil {
		t.Fatal(err)
	}
	if got := dailyOf(t, client, user.ID, "steps", "2026-03-01", "2026-03-02"); got["2026-03-01"].Sum != 10 || got["2026-03-02"].Sum != 20 {
		t.Fatalf("got %+v", got)
	}
	if n := countOf(t, client, `select count(*) from stale_days`) + countOf(t, client, `select count(*) from measure_totals where measure = 'gone'`); n != 0 {
		t.Fatalf("%d rows left", n)
	}
	if n := countOf(t, client, `select count(*) from raw_days`); n != 3 {
		t.Fatalf("raw_days = %d", n)
	}
	if people, err := measures.Waiting(client.Context()); err != nil || len(people) != 0 {
		t.Fatalf("waiting = %v", people)
	}
}

func TestANewMapDropsTheTotalsOfAKindItNoLongerReads(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		rawRow{kind: "health.oxygen_saturation", at: "2026-03-01T02:00:00Z", payload: map[string]any{"oxygen saturation percentage": "70"}},
		steps("2026-03-01T08:00:00Z", "Band", "10"))
	// As an older map left them: a kind it read, and one still read for
	// another measure.
	for _, query := range []string{
		`update measure_builds set version = version - 1`,
		`insert into measure_totals select id, 'spo2', '2026-03-01 02:00Z', 'google-takeout', 'health.oxygen_saturation', 'Band', 1, 70, 70, 70 from users`,
		`insert into measure_totals select id, 'distance', '2026-03-01 08:00Z', 'google-takeout', 'health.steps', 'Band', 1, 10, 10, 10 from users`,
	} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := jobs.QueueMeasures(client.Context()); err != nil {
		t.Fatal(err)
	}
	if n := countOf(t, client, `select count(*) from measure_totals where measure <> 'steps'`); n != 0 {
		t.Fatalf("%d old totals left", n)
	}
	if n := countOf(t, client, `select count(*) from measure_totals`); n != 1 {
		t.Fatalf("%d totals", n)
	}
	if n := countOf(t, client, `select count(*) from raw_records`); n != 2 {
		t.Fatalf("%d records", n)
	}
}

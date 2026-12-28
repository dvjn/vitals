package feature_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

// rawRow is a record to put straight into the raw store.
type rawRow struct {
	kind    string
	id      string
	at      string
	payload map[string]any
	deleted bool
}

func storeRows(t *testing.T, client *laraveltest.Client, userID int64, rows ...rawRow) {
	t.Helper()
	storeRowsFrom(t, client, userID, "google-takeout", rows...)
}

func storeRowsFrom(t *testing.T, client *laraveltest.Client, userID int64, source string, rows ...rawRow) {
	t.Helper()
	for _, row := range rows {
		at, err := time.Parse(time.RFC3339, row.at)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(row.payload)
		if err != nil {
			t.Fatal(err)
		}
		id := row.id
		if id == "" {
			id = row.kind + "@" + row.at
		}
		input := actions.RawInput{Kind: row.kind, ExternalID: id, RecordedAt: &at, Payload: payload, Deleted: row.deleted}
		if _, err := actions.StoreRawRecords(client.Context(), userID, source, []actions.RawInput{input}); err != nil {
			t.Fatal(err)
		}
	}
}

func dailyRow(kind, date, field, value string) rawRow {
	return rawRow{kind: kind, at: date + "T00:00:00Z", payload: map[string]any{field: value}}
}

func steps(at, origin, count string) rawRow {
	return rawRow{kind: "health.steps", id: origin + "@" + at, at: at, payload: map[string]any{
		"timestamp": at, "data source": origin, "steps": count,
	}}
}

func sleep(id, kind, start, end, asleep string) rawRow {
	return rawRow{kind: "health.user_sleeps", id: id, at: start, payload: map[string]any{
		"sleep_id": id, "sleep_type": kind, "sleep_start": start, "sleep_end": end, "minutes_asleep": asleep,
	}}
}

func stage(sleepID, kind, start, end string) rawRow {
	return rawRow{kind: "health.user_sleep_stages", at: start, payload: map[string]any{
		"sleep_id": sleepID, "sleep_stage_type": kind, "sleep_stage_start": start, "sleep_stage_end": end,
	}}
}

func TestHomeHighlightsADailyValueWithTheDaysBeforeItAndTheirAverage(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	resting := func(date, bpm string) rawRow {
		return dailyRow("health.daily_resting_heart_rate", date, "beats per minute", bpm)
	}
	storeRows(t, client, user.ID,
		resting("2024-03-01", "70"),
		resting("2024-03-07", "50"),
		resting("2024-03-12", "60"),
		resting("2024-03-13", "64"),
		resting("2024-03-14", "58.5"),
		// The latest row holds no value, so the day before leads.
		resting("2024-03-15", ""),
		dailyRow("health.daily_heart_rate_variability", "2024-03-14", "average heart rate variability milliseconds", "41"),
	)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("Home").
		AssertProp("highlights.sleep", nil).
		AssertPropCount("highlights.metrics", 2).
		AssertProp("highlights.metrics.0.kind", "health.daily_resting_heart_rate").
		AssertProp("highlights.metrics.0.label", "Resting HR").
		AssertProp("highlights.metrics.0.date", "2024-03-14").
		AssertProp("highlights.metrics.0.value", 58.5).
		AssertPropCount("highlights.metrics.0.recent", 14).
		AssertProp("highlights.metrics.0.recent.0", 70).
		AssertProp("highlights.metrics.0.recent.1", nil).
		AssertProp("highlights.metrics.0.recent.13", 58.5).
		// The seven days before the 14th hold 50, 60 and 64.
		AssertProp("highlights.metrics.0.average", 58).
		AssertProp("highlights.metrics.1.label", "HRV").
		AssertProp("highlights.metrics.1.value", 41).
		AssertProp("highlights.metrics.1.average", nil)
}

func TestHomeSumsADaysStepsOfTheDeviceWithTheMost(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		steps("2024-03-09T10:00:00Z", "Band", "300"),
		steps("2024-03-10T08:00:00Z", "Band", "100"),
		steps("2024-03-10T08:01:00Z", "Band", "50"),
		steps("2024-03-10T08:00:00Z", "Phone", "120"),
		steps("2024-03-10T09:00:00Z", "Band", "none"),
		// 20:00 UTC is the next day in India.
		steps("2024-03-10T20:00:00Z", "Band", "7"),
		dailyRow("fit.daily_activity_metrics", "2024-01-05", "Step count", "9000"),
	)

	// An older name of the timezone, which the database may not know.
	client.ActingAs(&user).Get("/?tz=Asia/Calcutta").AssertOK().
		AssertPropCount("highlights.metrics", 1).
		AssertProp("highlights.metrics.0.kind", "health.steps").
		AssertProp("highlights.metrics.0.date", "2024-03-11").
		AssertProp("highlights.metrics.0.value", 7).
		AssertProp("highlights.metrics.0.origin", "Band").
		AssertProp("highlights.metrics.0.recent.12", 150).
		AssertProp("highlights.metrics.0.recent.11", 300).
		AssertProp("highlights.metrics.0.average", 225)
}

func TestHomeTakesStepsFromASourcesDailyCountWithoutCountedMinutes(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		dailyRow("fit.daily_activity_metrics", "2024-01-04", "Step count", "8000"),
		dailyRow("fit.daily_activity_metrics", "2024-01-05", "Step count", "9000"),
	)

	client.ActingAs(&user).Get("/").AssertOK().
		AssertProp("highlights.metrics.0.kind", "fit.daily_activity_metrics").
		AssertProp("highlights.metrics.0.date", "2024-01-05").
		AssertProp("highlights.metrics.0.value", 9000).
		AssertProp("highlights.metrics.0.average", 8000)
}

func TestHomeShowsTheLatestNightsSleepWithItsStages(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		sleep("before", "STAGES", "2024-03-08T22:00:00Z", "2024-03-09T06:00:00Z", "440"),
		// Two readings of one night: the one with stages is shown.
		sleep("plain", "CLASSIC", "2024-03-09T22:00:00Z", "2024-03-10T06:10:00Z", "480"),
		sleep("staged", "STAGES", "2024-03-09T22:30:00Z", "2024-03-10T06:00:00Z", "420"),
		stage("staged", "LIGHT", "2024-03-09T22:30:00Z", "2024-03-09T23:30:00Z"),
		stage("staged", "DEEP", "2024-03-09T23:30:00Z", "2024-03-10T00:00:00Z"),
		stage("plain", "ASLEEP", "2024-03-09T23:00:00Z", "2024-03-10T00:00:00Z"),
	)

	page := client.ActingAs(&user).Get("/").AssertOK()
	page.AssertProp("highlights.sleep.date", "2024-03-10").
		AssertProp("highlights.sleep.value", 420).
		AssertProp("highlights.sleep.start", "2024-03-09T22:30:00Z").
		AssertProp("highlights.sleep.end", "2024-03-10T06:00:00Z").
		AssertProp("highlights.sleep.average", 440).
		AssertProp("highlights.sleep.recent.12", 440).
		AssertPropCount("highlights.sleep.stages", 2).
		AssertProp("highlights.sleep.stages.1.label", "deep").
		AssertProp("highlights.sleep.stages.1.start", 3600).
		AssertProp("highlights.sleep.stages.1.end", 5400)
}

func TestHomeShowsTheLatestActivitiesWithoutReadingADay(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	for i := range 8 {
		storeWorkout(t, client, user.ID, fmt.Sprintf("%064d", i), time.Date(2024, 3, 1+i, 6, 0, 0, 0, time.UTC))
	}

	client.ActingAs(&user).Get("/").AssertOK().AssertPropCount("recent", 6).
		AssertProp("recent.0.start_time", "2024-03-08T06:00:00Z").AssertPropMissing("day")
}

func TestHomeIsCurrentFromAnySource(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		steps("2024-03-09T10:00:00Z", "Band", "300"),
		dailyRow("health.daily_resting_heart_rate", "2024-03-09", "beats per minute", "60"),
		sleep("old", "STAGES", "2024-03-08T22:00:00Z", "2024-03-09T06:00:00Z", "440"),
	)
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneSteps("2024-03-10T10:00:00Z", "com.fitbit.FitbitMobile", 500),
		phoneRow("heart_rate", "hr", "com.fitbit.FitbitMobile", "2024-03-10T07:10:00Z", "2024-03-10T07:11:00Z", map[string]any{
			"samples": []any{map[string]any{"time": "2024-03-10T07:10:20Z", "beatsPerMinute": 101}}}),
		phoneSleep("night", "2024-03-09T22:00:00Z", "2024-03-10T06:00:00Z", "2024-03-10T02:00:00Z"),
		phoneExercise("walk", "com.example.band", "walking", "2024-03-10T07:00:00Z", "2024-03-10T07:30:00Z"),
	)
	storeRowsFrom(t, client, user.ID, "google_health", rawRow{kind: "daily_resting_heart_rate", at: "2024-03-10T00:00:00Z",
		payload: map[string]any{"dailyRestingHeartRate": map[string]any{"beatsPerMinute": "57"}}})

	client.ActingAs(&user).Get("/").AssertOK().
		AssertProp("highlights.sleep.date", "2024-03-10").
		AssertProp("highlights.sleep.source", "health_connect").
		// Light until 02:00, awake for half an hour, then deep.
		AssertProp("highlights.sleep.value", 450).
		AssertPropCount("highlights.sleep.stages", 3).
		AssertProp("highlights.sleep.average", 440).
		AssertProp("highlights.metrics.0.value", 500).
		AssertProp("highlights.metrics.0.average", 300).
		AssertProp("highlights.metrics.0.origin", "Fitbit").
		AssertProp("highlights.metrics.1.value", 57).
		AssertProp("highlights.metrics.1.source", "google_health").
		AssertPropCount("recent", 1).
		AssertProp("recent.0.sport", "walking").
		AssertProp("recent.0.name", "Walking").
		AssertProp("recent.0.distance_m", nil).
		AssertPropCount("recent.0.heart_rate", 30).
		AssertProp("recent.0.heart_rate.0", 101).
		AssertPropCount("recent.0.route", 0)
}

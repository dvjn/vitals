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
		if _, err := actions.StoreRawRecords(client.Context(), userID, "google-takeout", []actions.RawInput{input}); err != nil {
			t.Fatal(err)
		}
	}
}

func heartRate(at string, bpm string) rawRow {
	return rawRow{kind: "health.heart_rate", at: at, payload: map[string]any{
		"timestamp": at, "data source": "Watch", "beats per minute": bpm,
	}}
}

func fitPoint(kind, start, end string, value map[string]any) rawRow {
	nanos := func(text string) string {
		at, _ := time.Parse(time.RFC3339, text)
		return fmt.Sprint(at.UnixNano())
	}
	return rawRow{kind: kind, at: start, payload: map[string]any{
		"fitValue": []any{map[string]any{"value": value}}, "startTimeNanos": nanos(start), "endTimeNanos": nanos(end),
	}}
}

func TestADayDrawsItsRecordsAsStored(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		heartRate("2024-03-01T10:00:00Z", "60.0"),
		heartRate("2024-03-01T10:01:30Z", "72.0"),
		heartRate("2024-03-01T10:04:59Z", "66.0"),
		heartRate("2024-03-01T10:05:00Z", "90.0"),
		heartRate("2024-03-01T11:00:00Z", "not a number"),
		heartRate("2024-03-02T00:00:00Z", "50.0"),
		rawRow{kind: "health.steps", at: "2024-03-01T08:00:00Z", payload: map[string]any{"steps": "12"}},
		fitPoint("fit.step_count.delta", "2024-03-01T09:00:00Z", "2024-03-01T09:01:00Z", map[string]any{"intVal": 80}),
		rawRow{kind: "health.user_sleep_stages", id: "night", at: "2024-02-29T23:30:00Z", payload: map[string]any{
			"sleep_stage_type": "DEEP", "sleep_stage_start": "2024-02-29T23:30:00Z", "sleep_stage_end": "2024-03-01T00:30:00Z",
		}},
		rawRow{kind: "health.user_sleep_stages", id: "before", at: "2024-02-29T22:00:00Z", payload: map[string]any{
			"sleep_stage_type": "LIGHT", "sleep_stage_start": "2024-02-29T22:00:00Z", "sleep_stage_end": "2024-02-29T23:30:00Z",
		}},
		rawRow{kind: "health.daily_resting_heart_rate", at: "2024-03-01T00:00:00Z", payload: map[string]any{
			"timestamp": "2024-03-01T00:00:00Z", "beats per minute": "58.5",
		}},
		rawRow{kind: "health.weight", at: "2024-03-01T07:00:00Z", payload: map[string]any{"weight grams": "70000"}},
	)

	client.ActingAs(&user).Get("/days?day=2024-03-01").AssertOK().AssertInertia("Day").
		AssertProp("timezone", "UTC").
		AssertProp("day.date", "2024-03-01").
		AssertProp("day.from", "2024-03-01T00:00:00Z").
		AssertProp("day.earlier", "2024-02-29").
		AssertProp("day.later", "2024-03-02").
		// Every kind with rows that day, whether or not the timeline draws it.
		AssertPropCount("day.kinds", 5).
		AssertProp("day.kinds.0.kind", "fit.step_count.delta").
		AssertProp("day.kinds.1.kind", "health.daily_resting_heart_rate").
		AssertProp("day.kinds.2.kind", "health.heart_rate").
		AssertProp("day.kinds.2.rows", 5).
		AssertPropCount("day.kinds.2.slots", 96).
		AssertProp("day.kinds.2.slots.40", 4).
		AssertProp("day.kinds.2.slots.44", 1).
		AssertProp("day.kinds.4.kind", "health.weight").
		// Heart rate: the lowest and highest sample of each five minutes.
		AssertPropCount("day.series", 1).
		AssertProp("day.series.0.label", "Heart rate").
		AssertProp("day.series.0.samples", 4).
		AssertPropCount("day.series.0.points", 2).
		AssertProp("day.series.0.points.0", []any{120.0, 60.0, 72.0}).
		AssertProp("day.series.0.points.1", []any{121.0, 90.0, 90.0}).
		// Amounts as stored: at an instant, or over the interval the point gives.
		AssertPropCount("day.deltas", 2).
		AssertProp("day.deltas.0.kind", "fit.step_count.delta").
		AssertProp("day.deltas.0.bars.0", []any{32400.0, 32460.0, 80.0}).
		AssertProp("day.deltas.1.kind", "health.steps").
		AssertProp("day.deltas.1.bars.0", []any{28800.0, 28800.0, 12.0}).
		// The stage that began the evening before and ran past midnight.
		AssertPropCount("day.spans", 1).
		AssertPropCount("day.spans.0.spans", 1).
		AssertProp("day.spans.0.spans.0.start", -1800).
		AssertProp("day.spans.0.spans.0.end", 1800).
		AssertProp("day.spans.0.spans.0.label", "DEEP").
		AssertPropCount("day.dailies", 1).
		AssertProp("day.dailies.0.kind", "health.daily_resting_heart_rate").
		AssertProp("day.dailies.0.payload.beats per minute", "58.5")
}

func TestDaysOpenAtTheDayOfTheLatestRecord(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		heartRate("2024-03-01T10:00:00Z", "60"),
		heartRate("2024-03-05T20:00:00Z", "61"),
	)

	client.ActingAs(&user).Get("/days").AssertOK().AssertProp("day.date", "2024-03-05")
	client.ActingAs(&user).Get("/days?day=nonsense").AssertOK().AssertProp("day.date", "2024-03-05")
}

func TestDaysAreReadInTheReadersTimezoneWhichIsRemembered(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID, heartRate("2024-03-01T20:00:00Z", "60"))

	// 20:00 UTC is 01:30 the next morning in India.
	client.ActingAs(&user).Get("/days?tz=Asia/Kolkata").AssertOK().
		AssertProp("timezone", "Asia/Kolkata").
		AssertProp("day.date", "2024-03-02").
		AssertProp("day.from", "2024-03-02T00:00:00+05:30").
		AssertProp("day.series.0.points.0", []any{18.0, 60.0, 60.0})
	client.ActingAs(&user).Get("/days").AssertOK().AssertProp("timezone", "Asia/Kolkata").AssertProp("day.date", "2024-03-02")
	client.ActingAs(&user).Get("/days?tz=Not/AZone").AssertOK().AssertProp("timezone", "Asia/Kolkata")
}

func TestTheTimelineDrawsEachRecordsLatestRevisionAndTheDayCountsEveryRow(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	changed, gone := heartRate("2024-03-01T10:00:00Z", "60"), heartRate("2024-03-01T12:00:00Z", "99")
	storeRows(t, client, user.ID, changed, gone)
	changed.payload["beats per minute"] = "64"
	gone.deleted = true
	storeRows(t, client, user.ID, changed, gone)

	client.ActingAs(&user).Get("/days?day=2024-03-01").AssertOK().
		AssertProp("day.kinds.0.rows", 4).
		AssertProp("day.series.0.samples", 1).
		AssertProp("day.series.0.points.0", []any{120.0, 64.0, 64.0})
}

func TestADayShowsItsMonthsDaysWithRecordsAndDailyValues(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	daily := func(at, bpm string) rawRow {
		return rawRow{kind: "health.daily_resting_heart_rate", at: at, payload: map[string]any{"beats per minute": bpm}}
	}
	storeRows(t, client, user.ID,
		heartRate("2024-03-01T10:00:00Z", "60"),
		heartRate("2024-03-01T11:00:00Z", "60"),
		heartRate("2024-03-31T23:59:59Z", "60"),
		heartRate("2024-04-01T00:00:00Z", "60"),
		daily("2024-03-02T00:00:00Z", "58.5"),
		daily("2024-03-04T00:00:00Z", "57"),
		daily("2024-02-29T00:00:00Z", "40"),
	)

	client.ActingAs(&user).Get("/days?day=2024-03-15").AssertOK().
		AssertProp("month.month", "2024-03").
		AssertPropCount("month.days", 31).
		AssertProp("month.days.0", "2024-03-01").
		AssertPropCount("month.presence", 2).
		AssertProp("month.presence.0.kind", "health.daily_resting_heart_rate").
		AssertProp("month.presence.0.days", []any{1.0, 3.0}).
		AssertProp("month.presence.1.kind", "health.heart_rate").
		AssertProp("month.presence.1.days", []any{0.0, 30.0}).
		AssertPropCount("month.dailies", 1).
		AssertProp("month.dailies.0.label", "Resting heart rate").
		AssertProp("month.dailies.0.field", "beats per minute").
		AssertPropCount("month.dailies.0.values", 31).
		AssertProp("month.dailies.0.values.0", nil).
		AssertProp("month.dailies.0.values.1", 58.5).
		AssertProp("month.dailies.0.values.3", 57)
}

func TestTheInventoryCountsEachKindsRowsByMonth(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		heartRate("2024-03-01T10:00:00Z", "60"),
		heartRate("2024-03-09T10:00:00Z", "60"),
		heartRate("2024-05-01T00:00:00Z", "60"),
	)

	client.ActingAs(&user).Get("/records").AssertOK().AssertInertia("Kinds").AssertDeferred("inventory").LoadDeferredProps().
		AssertPropCount("inventory", 1).
		AssertProp("inventory.0.kind", "health.heart_rate").
		AssertProp("inventory.0.records", 3).
		AssertProp("inventory.0.first_recorded_at", "2024-03-01T10:00:00Z").
		AssertProp("inventory.0.latest_recorded_at", "2024-05-01T00:00:00Z").
		// Months count from year 0: March 2024 is 2024×12+2.
		AssertProp("inventory.0.months", []any{[]any{24290.0, 2.0}, []any{24292.0, 1.0}})
}

func TestRecordsListsAKindsStoredRowsADayOrAllOfThem(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	changed := heartRate("2024-03-01T10:00:00Z", "60")
	storeRows(t, client, user.ID, changed, heartRate("2024-03-01T09:00:00Z", "55"), heartRate("2024-03-02T09:00:00Z", "70"))
	changed.payload["beats per minute"] = "64"
	storeRows(t, client, user.ID, changed)

	// A day's rows oldest first, every revision.
	client.ActingAs(&user).Get("/records?source=google-takeout&kind=health.heart_rate&day=2024-03-01").
		AssertOK().AssertInertia("Records").
		AssertProp("kind", "health.heart_rate").
		AssertProp("day", "2024-03-01").
		AssertProp("rows.total", 3).
		AssertProp("rows.data.0.payload.beats per minute", "55").
		AssertProp("rows.data.1.revision", 1).
		AssertProp("rows.data.1.payload.beats per minute", "60").
		AssertProp("rows.data.2.revision", 2).
		AssertProp("rows.data.2.payload.beats per minute", "64")

	// The whole kind newest first.
	client.ActingAs(&user).Get("/records?source=google-takeout&kind=health.heart_rate").AssertOK().
		AssertProp("day", "").
		AssertProp("rows.total", 4).
		AssertProp("rows.data.0.recorded_at", "2024-03-02T09:00:00Z")

	client.ActingAs(&user).Get("/records?source=google-takeout&kind=health.steps").AssertOK().AssertProp("rows.total", 0)
}

func TestRecordsNeedSigningIn(t *testing.T) {
	client := tests.New(t)

	client.Get("/records?source=strava&kind=activity_file").AssertRedirect("/login")
}

func TestTheInventoryFollowsARecordDeletedAndStoredAgain(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	row := heartRate("2024-03-01T10:00:00Z", "60")
	storeRows(t, client, user.ID, row, heartRate("2024-03-02T10:00:00Z", "61"))
	row.deleted = true
	storeRows(t, client, user.ID, row)

	client.ActingAs(&user).Get("/records").LoadDeferredProps().
		AssertProp("inventory.0.records", 1).AssertProp("inventory.0.deleted", 1).AssertProp("inventory.0.revisions", 3)

	row.deleted = false
	storeRows(t, client, user.ID, row)
	client.ActingAs(&user).Get("/records").LoadDeferredProps().
		AssertProp("inventory.0.records", 2).AssertProp("inventory.0.deleted", 0).AssertProp("inventory.0.revisions", 4)
}

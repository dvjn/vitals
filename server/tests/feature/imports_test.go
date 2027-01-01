package feature_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/muktihari/fit/profile/typedef"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

type entry struct{ name, content string }

func zipOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := archive.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func importArchive(client *laraveltest.Client, user *models.User, kind, name string, content []byte) *webtest.Response {
	return importFiles(client, user, kind, entry{name, string(content)})
}

func importFiles(client *laraveltest.Client, user *models.User, kind string, files ...entry) *webtest.Response {
	uploads := make([]webtest.File, len(files))
	for i, f := range files {
		uploads[i] = webtest.File{Field: "files[]", Name: f.name, Content: []byte(f.content)}
	}
	return client.ActingAs(user).Upload("/imports", url.Values{"kind": {kind}}, uploads...)
}

func latestImport(t *testing.T, client *laraveltest.Client) models.Import {
	t.Helper()
	imp, err := model.Query[models.Import]().OrderByDesc("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

func assertImported(t *testing.T, imp models.Import, status string, created, unchanged, skipped int) {
	t.Helper()
	if imp.Status != status || imp.Created != created || imp.Unchanged != unchanged || imp.Skipped != skipped {
		t.Fatalf("import = %s, created %d, unchanged %d, skipped %d (error %v); want %s, %d, %d, %d",
			imp.Status, imp.Created, imp.Unchanged, imp.Skipped, imp.Error, status, created, unchanged, skipped)
	}
}

func payloadOf(t *testing.T, client *laraveltest.Client, source, externalID string) map[string]any {
	t.Helper()
	record, err := model.Query[models.RawRecord]().
		WhereEq("source", source).WhereEq("external_id", externalID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(record.Payload.V, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func stravaArchive(t *testing.T) []byte {
	return stravaArchiveWith(t, fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true}))
}

// stravaArchiveWith is a Strava archive of three activities: a run with the
// FIT file, gzipped as Strava ships it, an evening run with a GPX file, and a
// manual activity with no file.
func stravaArchiveWith(t *testing.T, fit []byte) []byte {
	return zipOf(t,
		entry{"activities.csv", "\ufeffActivity ID,Activity Date,Activity Name,Distance,Filename,Distance\n" +
			"123,\"Jan 2, 2024, 7:04:05\u202fAM\",Morning Run,10.2,activities/123.fit.gz,10200.0\n" +
			"124,\"Jan 3, 2024, 6:00:00 PM\",Evening Run,5.0,activities/124.gpx,5000.0\n" +
			"125,\"Jan 4, 2024, 8:00:00 AM\",Treadmill,3.0,,3000.0\n"},
		entry{"activities/123.fit.gz", string(gzipped(t, fit))},
		entry{"activities/124.gpx", gpxTrack},
		entry{"profile.csv", "Athlete ID\n1\n"},
	)
}

func TestAStravaArchiveImportsItsActivitiesAndFiles(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	fit := fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true})

	importArchive(client, &user, "strava", "export_1.zip", stravaArchiveWith(t, fit)).AssertRedirect("/imports")

	imp := latestImport(t, client)
	assertImported(t, imp, models.ImportDone, 5, 0, 0)
	client.AssertDatabaseCount("raw_records", 5)
	client.AssertDatabaseHas("raw_records", db.Values{"source": "strava", "kind": "activity", "external_id": "125"})
	client.AssertDatabaseCount("raw_files", 2)

	run := payloadOf(t, client, "strava", "123")
	if run["Distance"] != "10.2" || run["Distance#2"] != "10200.0" || run["Activity Name"] != "Morning Run" {
		t.Fatalf("payload = %v", run)
	}
	sum := sha(fit)
	if file, _ := run["file"].(map[string]any); file["sha256"] != sum || file["name"] != "123.fit" || file["format"] != "fit" {
		t.Fatalf("file = %v", run["file"])
	}
	assertSummary(t, "archive fit", activityFileSummary(t, client, sum), map[string]any{"sport": "running", "has_heart_rate": true})
	client.AssertDatabaseHas("raw_files", db.Values{"user_id": user.ID, "sha256": sum, "media_type": "application/vnd.ant.fit"})
	client.Disk("local").
		AssertContents(fmt.Sprintf("raw-files/%d/%s/%s", user.ID, sum[:2], sum), string(fit)).
		AssertMissing(imp.Path)
	if _, ok := payloadOf(t, client, "strava", "125")["file"]; ok {
		t.Fatal("a manual activity has no file")
	}

	record, err := model.Query[models.RawRecord]().WhereEq("external_id", "123").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if record.RecordedAt == nil || record.RecordedAt.UTC().Format("2006-01-02T15:04:05") != "2024-01-02T07:04:05" {
		t.Fatalf("recorded_at = %v", record.RecordedAt)
	}
}

func TestImportingTheSameArchiveAgainChangesNothing(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	importArchive(client, &user, "strava", "export_1.zip", stravaArchive(t))
	importArchive(client, &user, "strava", "export_1.zip", stravaArchive(t))

	assertImported(t, latestImport(t, client), models.ImportDone, 0, 5, 0)
	client.AssertDatabaseCount("raw_records", 5)
	client.AssertDatabaseCount("raw_files", 2)
}

// takeoutArchive mirrors the layout of a Takeout of Google Fit and Google
// Health, with made-up values.
func takeoutArchive(t *testing.T) []byte {
	const health = "Takeout/Google Health/"
	return zipOf(t,
		entry{"Takeout/Fit/All Data/raw_com.google.heart_rate.bpm_com.example.watch.json", `{
			"Data Source": "raw:com.google.heart_rate.bpm:com.example.watch",
			"Data Points": [
				{"fitValue": [{"value": {"fpVal": 61}}], "originDataSourceId": "", "endTimeNanos": "1704096000000000000", "dataTypeName": "com.google.heart_rate.bpm", "startTimeNanos": "1704096000000000000", "modifiedTimeMillis": "1704096001000", "rawTimestampNanos": "0"},
				{"fitValue": [{"value": {"fpVal": 64}}], "originDataSourceId": "", "endTimeNanos": "1704096060000000000", "dataTypeName": "com.google.heart_rate.bpm", "startTimeNanos": "1704096060000000000", "modifiedTimeMillis": "1704096061000", "rawTimestampNanos": "0"}
			]}`},
		entry{"Takeout/Fit/All Data/derived_com.google.heart_rate.bpm_com.google.android.gms_merge_heart_rate_bpm.json", `{
			"Data Points": [
				{"fitValue": [{"value": {"fpVal": 61}}], "originDataSourceId": "raw:com.google.heart_rate.bpm:com.example.watch", "endTimeNanos": "1704096000000000000", "dataTypeName": "com.google.heart_rate.bpm", "startTimeNanos": "1704096000000000000", "modifiedTimeMillis": "1704096001000", "rawTimestampNanos": "0"}
			],
			"Data Source": "derived:com.google.heart_rate.bpm:com.google.android.gms:merge_heart_rate_bpm"}`},
		entry{"Takeout/Fit/All Sessions/2024-01-05T07_00_00+05_30_RUNNING.json",
			`{"fitnessActivity": "running", "startTime": "2024-01-05T01:30:00.000Z", "endTime": "2024-01-05T02:00:00.000Z", "duration": "1800.000s", "segment": [], "aggregate": [{"metricName": "com.google.step_count.delta", "intValue": 4200}], "application": {"packageName": "com.example.runner"}}`},
		entry{"Takeout/Fit/Daily activity metrics/2024-01-01.csv",
			"Start time,End time,Move Minutes count,Step count\n00:00:00.000+05:30,00:15:00.000+05:30,,120\n00:15:00.000+05:30,00:30:00.000+05:30,3,\n"},
		entry{"Takeout/Fit/Daily activity metrics/Daily activity metrics.csv", "Date,Move Minutes count,Step count\n2024-01-01,3,120\n"},
		entry{"Takeout/Fit/Activities/2024-01-04T08_00_00Z_Running.tcx", tcxActivity},
		entry{health + "Physical Activity_GoogleData/Heart Rate/heart_rate_2024-01-01.csv",
			"timestamp,beats per minute,data source\n2024-01-01T08:00:00Z,61,watch\n2024-01-01T08:00:00Z,62,phone\n"},
		entry{health + "Physical Activity_GoogleData/Heart Rate/heart_rate_2024-02-01.csv",
			"timestamp,beats per minute,data source\n2024-01-01T08:00:00Z,61,watch\n2024-01-01T08:00:00Z,65,watch\n2024-02-01T08:00:00Z,63,watch\n"},
		entry{health + "Physical Activity_GoogleData/Heart Rate/heart_rate_readme.txt", "About these files."},
		entry{health + "Health Fitness Data_GoogleData/UserSleeps_2024-01-01.csv",
			"sleep_id,sleep_type,minutes_asleep,sleep_start,sleep_end,sleep_last_updated\n4100000000000000001,stages,420,2024-01-01T17:00:00Z,2024-01-02T00:30:00Z,2024-01-02T01:00:00Z\n"},
		entry{health + "Health Fitness Data_GoogleData/UserAppSettingData.csv", "value_time,setting_name,setting_value\n2024-01-01T00:00:00Z,units,metric\n"},
		entry{health + "Device Events_GoogleData/ChargerEvents.json",
			`[{"event": {"chargerState": {"isCharging": true, "percentage": 40}}, "timestamp": "2024-01-01T09:00:00.000Z"}]`},
		entry{health + "SURVEYS_GoogleData/feedback/v1_answers.csv", "survey_name,timestamp\nthumbs,2024-01-01T00:00:00Z\n"},
		entry{"Takeout/Fitbit/Global Export Data/heart_rate-2024-01-01.json", `[{"dateTime":"01/01/24 08:00:00","value":{"bpm":60,"confidence":2}}]`},
		entry{"Takeout/Fitbit/Global Export Data/broken.json", `[{"dateTime":`},
		entry{"Takeout/archive_browser.html", "<html></html>"},
	)
}

func TestATakeoutImportStoresItsRecordsAndSkipsTheRest(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	importArchive(client, &user, "google-takeout", "takeout-001.zip", takeoutArchive(t)).AssertRedirect("/imports")

	// The repeated heart-rate row is stored once and counted unchanged; the
	// readme, the app setting, the survey, the broken JSON and the page are
	// skipped.
	assertImported(t, latestImport(t, client), models.ImportDone, 15, 1, 5)
	for kind, n := range map[string]int{
		"fit.heart_rate.bpm":                   3,
		"fit.session":                          1,
		"fit.activity_metrics":                 2,
		"fit.daily_activity_metrics":           1,
		"activity_file":                        1,
		"health.heart_rate":                    4,
		"health.user_sleeps":                   1,
		"health.device_events.charger_events":  1,
		"fitbit/global_export_data/heart_rate": 1,
	} {
		count, err := db.Table("raw_records").WhereEq("source", "google-takeout").WhereEq("kind", kind).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		if int(count) != n {
			t.Errorf("%s: %d records, want %d", kind, count, n)
		}
	}
	client.AssertDatabaseCount("raw_files", 1)

	for kind, want := range map[string]string{
		"fit.session":          "2024-01-05T01:30:00Z",
		"fit.activity_metrics": "2023-12-31T18:30:00Z",
		"health.user_sleeps":   "2024-01-01T17:00:00Z",
	} {
		at, err := db.SelectOne[time.Time](client.Context(),
			"select min(recorded_at) from raw_records where kind = ?", kind)
		if err != nil {
			t.Fatal(err)
		}
		if got := at.UTC().Format(time.RFC3339); got != want {
			t.Errorf("%s recorded at %s, want %s", kind, got, want)
		}
	}
	at, err := db.SelectOne[time.Time](client.Context(),
		"select min(recorded_at) from raw_records where kind = 'fit.heart_rate.bpm'")
	if err != nil || !at.Equal(time.Unix(1704096000, 0)) {
		t.Errorf("heart-rate point recorded at %v (%v)", at, err)
	}

	point, err := db.SelectOne[string](client.Context(),
		"select payload->>'dataSource' from raw_records where kind = 'fit.heart_rate.bpm' and payload->>'originDataSourceId' <> ''")
	if err != nil || point != "derived:com.google.heart_rate.bpm:com.google.android.gms:merge_heart_rate_bpm" {
		t.Errorf("point's data source = %q (%v)", point, err)
	}

	importArchive(client, &user, "google-takeout", "takeout-001.zip", takeoutArchive(t))
	assertImported(t, latestImport(t, client), models.ImportDone, 0, 16, 5)
	client.AssertDatabaseCount("raw_records", 15)
}

func TestARowOfATakeoutThatChangesIsANewRevision(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	sleeps := func(minutes, updated string) []byte {
		return zipOf(t, entry{"Takeout/Google Health/Health Fitness Data_GoogleData/UserSleeps_2024-01-01.csv",
			"sleep_id,minutes_asleep,sleep_start,sleep_last_updated\n4100000000000000001," + minutes + ",2024-01-01T17:00:00Z," + updated + "\n"})
	}

	importArchive(client, &user, "google-takeout", "takeout-001.zip", sleeps("420", "2024-01-02T01:00:00Z"))
	importArchive(client, &user, "google-takeout", "takeout-002.zip", sleeps("435", "2024-01-03T01:00:00Z"))

	if imp := latestImport(t, client); imp.Updated != 1 {
		t.Fatalf("import updated %d records, want 1", imp.Updated)
	}
	client.AssertDatabaseHas("raw_records", db.Values{"kind": "health.user_sleeps", "revision": 2})
	client.AssertDatabaseCount("raw_records", 2)
}

func TestAnImportNeedsAKindAndFiles(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	importArchive(client, &user, "garmin", "notes.txt", []byte("not a zip")).AssertInvalid("kind", "files.0")
	client.ActingAs(&user).Post("/imports", url.Values{"kind": {"strava"}}).AssertInvalid("files")
	client.AssertDatabaseEmpty("imports")
}

func TestPeopleSeeOnlyTheirOwnImports(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	me := client.Create(factories.User)
	other := client.Create(factories.User)
	for _, owner := range []models.User{me, other} {
		imp := models.Import{UserID: owner.ID, Kind: "strava", Name: owner.Email + ".zip", Path: "imports/" + owner.Email, Status: models.ImportDone}
		if err := model.Create(client.Context(), &imp); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&me).Get("/imports").AssertOK().AssertInertia("Imports").
		AssertProp("imports.total", 1).
		AssertProp("imports.data.0.name", me.Email+".zip")
}

func TestGuestsCantImport(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())

	client.Get("/imports").AssertRedirect("/login")
	client.Upload("/imports", url.Values{"kind": {"strava"}}, webtest.File{Field: "files[]", Name: "a.zip", Content: zipOf(t)}).
		AssertRedirect("/login")
}

func TestAnImportRemovedBeforeItRunsIsDropped(t *testing.T) {
	client := tests.New(t)

	client.Attempt(jobs.RunImport{ImportID: 404}).AssertDeleted()
}

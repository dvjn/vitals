package feature_test

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/muktihari/fit/encoder"
	"github.com/muktihari/fit/profile/basetype"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/mesgdef"
	"github.com/muktihari/fit/profile/typedef"
	"github.com/muktihari/fit/proto"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

type fitOptions struct {
	sport typedef.Sport
	// heartRate gives every sample a heart rate, from 140 to 159 bpm.
	heartRate bool
	// developer adds a developer field, as recording apps do.
	developer bool
	// timestampOnly puts a sample holding only its time between the others.
	timestampOnly bool
}

var fitStart = time.Date(2024, 1, 2, 7, 4, 5, 0, time.UTC)

// fitActivity is a minute-long FIT activity of 60 samples a second apart, 500
// metres in one session, with no heart-rate totals in the session so they
// come from the samples.
func fitActivity(t *testing.T, o fitOptions) []byte {
	t.Helper()
	activity := filedef.NewActivity()
	activity.FileId.SetType(typedef.FileActivity).SetTimeCreated(fitStart).
		SetManufacturer(typedef.ManufacturerDevelopment).SetProduct(7)

	if o.developer {
		activity.DeveloperDataIds = append(activity.DeveloperDataIds,
			mesgdef.NewDeveloperDataId(nil).SetDeveloperDataIndex(0).SetApplicationId(make([]byte, 16)))
		activity.FieldDescriptions = append(activity.FieldDescriptions,
			mesgdef.NewFieldDescription(nil).SetDeveloperDataIndex(0).SetFieldDefinitionNumber(0).
				SetFitBaseTypeId(basetype.Uint8).SetFieldName([]string{"effort"}))
	}
	for i := range 60 {
		at := fitStart.Add(time.Duration(i) * time.Second)
		record := mesgdef.NewRecord(nil).SetTimestamp(at).
			SetPositionLat(int32(600_000_000 + i*1000)).SetPositionLong(int32(150_000_000 + i*1000)).
			SetDistance(uint32(i * 847))
		if o.heartRate {
			record.SetHeartRate(uint8(140 + i%20))
		}
		if o.developer {
			record.SetDeveloperFields(proto.DeveloperField{Num: 0, DeveloperDataIndex: 0, Value: proto.Uint8(5)})
		}
		activity.Records = append(activity.Records, record)
		if o.timestampOnly {
			activity.Records = append(activity.Records, mesgdef.NewRecord(nil).SetTimestamp(at))
		}
	}
	end := fitStart.Add(time.Minute)
	activity.Laps = append(activity.Laps, mesgdef.NewLap(nil).SetTimestamp(end).SetStartTime(fitStart))
	activity.Sessions = append(activity.Sessions, mesgdef.NewSession(nil).
		SetTimestamp(end).SetStartTime(fitStart).SetSport(o.sport).
		SetTotalElapsedTime(60_000).SetTotalTimerTime(59_000).SetTotalDistance(50_000))
	activity.Activity = mesgdef.NewActivity(nil).SetTimestamp(end).SetNumSessions(1)

	fit := activity.ToFIT(nil)
	var buf bytes.Buffer
	if err := encoder.New(&buf, encoder.WithProtocolVersion(proto.V2)).Encode(&fit); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// A GPX track of three points along a meridian, 0.001° apart, with heart
// rates 120, 130 and 140.
const gpxTrack = `<?xml version="1.0"?>
<gpx version="1.1" xmlns="http://www.topografix.com/GPX/1/1" xmlns:gpxtpx="http://www.garmin.com/xmlschemas/TrackPointExtension/v1">
<trk><type>running</type><trkseg>
<trkpt lat="45.000" lon="7.000"><time>2024-01-03T18:00:00Z</time><extensions><gpxtpx:TrackPointExtension><gpxtpx:hr>120</gpxtpx:hr></gpxtpx:TrackPointExtension></extensions></trkpt>
<trkpt lat="45.001" lon="7.000"><time>2024-01-03T18:00:30Z</time><extensions><gpxtpx:TrackPointExtension><gpxtpx:hr>130</gpxtpx:hr></gpxtpx:TrackPointExtension></extensions></trkpt>
<trkpt lat="45.002" lon="7.000"><time>2024-01-03T18:01:00Z</time><extensions><gpxtpx:TrackPointExtension><gpxtpx:hr>140</gpxtpx:hr></gpxtpx:TrackPointExtension></extensions></trkpt>
</trkseg></trk></gpx>`

// A TCX activity of two laps, 300 s and 1,200 m in all, without positions.
const tcxActivity = `<?xml version="1.0"?>
<TrainingCenterDatabase xmlns="http://www.garmin.com/xmlschemas/TrainingCenterDatabase/v2">
<Activities><Activity Sport="Running"><Id>2024-01-04T08:00:00Z</Id>
<Lap StartTime="2024-01-04T08:00:00Z"><TotalTimeSeconds>150</TotalTimeSeconds><DistanceMeters>600</DistanceMeters>
<AverageHeartRateBpm><Value>200</Value></AverageHeartRateBpm>
<Track><Trackpoint><Time>2024-01-04T08:00:00Z</Time><HeartRateBpm><Value>110</Value></HeartRateBpm></Trackpoint></Track></Lap>
<Lap StartTime="2024-01-04T08:02:30Z"><TotalTimeSeconds>150</TotalTimeSeconds><DistanceMeters>600</DistanceMeters>
<Track><Trackpoint><Time>2024-01-04T08:05:00Z</Time><HeartRateBpm><Value>130</Value></HeartRateBpm></Trackpoint></Track></Lap>
</Activity></Activities></TrainingCenterDatabase>`

func activityFileSummary(t *testing.T, client *laraveltest.Client, sum string) map[string]any {
	t.Helper()
	payload := payloadOf(t, client, "strava", sum)
	if file, _ := payload["file"].(map[string]any); file["sha256"] != sum {
		t.Fatalf("file = %v", payload["file"])
	}
	summary, _ := payload["summary"].(map[string]any)
	return summary
}

func assertSummary(t *testing.T, name string, summary map[string]any, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if fmt.Sprint(summary[key]) != fmt.Sprint(value) {
			t.Errorf("%s: %s = %v, want %v (summary %v)", name, key, summary[key], value, summary)
		}
	}
}

func TestStravaActivityFilesImportOnTheirOwn(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	withHR := fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true})
	withoutHR := fitActivity(t, fitOptions{sport: typedef.SportHiking, developer: true, timestampOnly: true})

	importFiles(client, &user, "strava",
		entry{"Morning_Run.fit", string(withHR)},
		entry{"Hike.fit.gz", string(gzipped(t, withoutHR))},
		entry{"Evening_Run.gpx", gpxTrack},
		entry{"Track.tcx", tcxActivity},
	).AssertRedirect("/imports")

	imp := latestImport(t, client)
	assertImported(t, imp, models.ImportDone, 4, 0, 0)
	if imp.Name != "Morning_Run.fit and 3 more" || imp.Unreadable != 0 {
		t.Fatalf("import = %q, %d unreadable", imp.Name, imp.Unreadable)
	}
	client.AssertDatabaseCount("raw_files", 4)
	client.AssertDatabaseHas("raw_records", db.Values{"source": "strava", "kind": "activity_file", "external_id": sha(withoutHR)})

	assertSummary(t, "with heart rate", activityFileSummary(t, client, sha(withHR)), map[string]any{
		"sport": "running", "start_time": "2024-01-02T07:04:05Z", "elapsed_seconds": 60, "timer_seconds": 59,
		"distance_m": 500, "samples": 60, "has_gps": true, "has_heart_rate": true,
		"avg_heart_rate": 150, "max_heart_rate": 159, "manufacturer": "development", "product": 7,
	})
	assertSummary(t, "without heart rate", activityFileSummary(t, client, sha(withoutHR)), map[string]any{
		"sport": "hiking", "samples": 120, "has_gps": true, "has_heart_rate": false,
		"avg_heart_rate": nil, "distance_m": 500,
	})
	assertSummary(t, "gpx", activityFileSummary(t, client, sha([]byte(gpxTrack))), map[string]any{
		"sport": "running", "start_time": "2024-01-03T18:00:00Z", "elapsed_seconds": 60, "distance_m": 222.39,
		"samples": 3, "has_gps": true, "avg_heart_rate": 130, "max_heart_rate": 140,
	})
	assertSummary(t, "tcx", activityFileSummary(t, client, sha([]byte(tcxActivity))), map[string]any{
		"sport": "running", "start_time": "2024-01-04T08:00:00Z", "timer_seconds": 300, "distance_m": 1200,
		"elapsed_seconds": 300, "has_gps": false, "avg_heart_rate": 120, "max_heart_rate": 130,
	})

	file := payloadOf(t, client, "strava", sha(withoutHR))["file"].(map[string]any)
	if file["name"] != "Hike.fit" || file["format"] != "fit" {
		t.Fatalf("file = %v", file)
	}
	client.Disk("local").AssertContents(fmt.Sprintf("raw-files/%d/%s/%s", user.ID, sha(withoutHR)[:2], sha(withoutHR)), string(withoutHR))

	importFiles(client, &user, "strava",
		entry{"Morning_Run.fit", string(withHR)},
		entry{"Hike.fit.gz", string(gzipped(t, withoutHR))},
		entry{"Evening_Run.gpx", gpxTrack},
		entry{"Track.tcx", tcxActivity},
	)
	assertImported(t, latestImport(t, client), models.ImportDone, 0, 4, 0)
	client.AssertDatabaseCount("raw_files", 4)
}

func TestAZipOfActivityFilesImportsAndSkipsTheRest(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	run := fitActivity(t, fitOptions{sport: typedef.SportRunning})

	importArchive(client, &user, "strava", "runs.zip", zipOf(t,
		entry{"runs/a.fit", string(run)},
		entry{"runs/a-again.fit.gz", string(gzipped(t, run))},
		entry{"runs/notes.txt", "Felt good."},
	)).AssertRedirect("/imports")

	assertImported(t, latestImport(t, client), models.ImportDone, 1, 0, 1)
	client.AssertDatabaseCount("raw_records", 1)
	client.AssertDatabaseCount("raw_files", 1)
}

func TestAnActivityFileThatCantBeReadIsKeptWithoutASummary(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	importFiles(client, &user, "strava", entry{"broken.fit", "\x0e\x10not a fit file"}).AssertRedirect("/imports")

	imp := latestImport(t, client)
	assertImported(t, imp, models.ImportDone, 1, 0, 0)
	if imp.Unreadable != 1 {
		t.Fatalf("unreadable = %d", imp.Unreadable)
	}
	payload := payloadOf(t, client, "strava", sha([]byte("\x0e\x10not a fit file")))
	if summary, ok := payload["summary"]; !ok || summary != nil {
		t.Fatalf("summary = %v", payload["summary"])
	}
	client.AssertDatabaseCount("raw_files", 1)
}

func TestAnActivityFileThenTheArchiveHoldingItKeepOneRecord(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	run := fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true})

	importFiles(client, &user, "strava", entry{"123.fit", string(run)})
	assertImported(t, latestImport(t, client), models.ImportDone, 1, 0, 0)

	importArchive(client, &user, "strava", "export_1.zip", stravaArchiveWith(t, run))
	// The archive's three activities and its GPX file are new; the FIT file
	// was already there.
	assertImported(t, latestImport(t, client), models.ImportDone, 4, 1, 0)
	client.AssertDatabaseCount("raw_files", 2)
	count, err := db.Table("raw_records").WhereEq("kind", "activity_file").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("%d activity files, want 2", count)
	}
	if file, _ := payloadOf(t, client, "strava", "123")["file"].(map[string]any); file["sha256"] != sha(run) {
		t.Fatalf("file = %v", file)
	}
}

func TestStravaNeedsAnArchiveOrActivityFiles(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	importArchive(client, &user, "strava", "other.zip", zipOf(t, entry{"profile.json", "{}"})).AssertRedirect("/imports")

	imp := latestImport(t, client)
	if imp.Status != models.ImportFailed || imp.Error == nil || !strings.Contains(*imp.Error, "activities.csv") {
		t.Fatalf("import = %s, %v", imp.Status, imp.Error)
	}
}

func TestOnlyStravaTakesActivityFiles(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	run := fitActivity(t, fitOptions{sport: typedef.SportRunning})

	importFiles(client, &user, "google-takeout", entry{"run.fit", string(run)}).AssertInvalid("files.0")
	importFiles(client, &user, "strava", entry{"run.fit", string(run)}, entry{"notes.txt", "hi"}).AssertInvalid("files.1")
	client.AssertDatabaseEmpty("imports")
}

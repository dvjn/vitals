package feature_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/muktihari/fit/profile/typedef"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"app/actions"
	"app/activities"
	"app/archives"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestHomeWithoutRecordsIsEmpty(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("Home").
		AssertProp("empty", true).AssertPropCount("recent", 0).
		AssertProp("highlights.sleep", nil).AssertPropCount("highlights.metrics", 0)
}

func TestHomeShowsActivitiesNewestFirstAsTheirFilesRecordedThem(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	fit := fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true})

	importFiles(client, &user, "strava",
		entry{"Morning_Loop.fit", string(fit)},
		entry{"Evening.gpx", gpxTrack},
	).AssertRedirect("/imports")

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("Home").
		AssertPropCount("recent", 2).
		AssertProp("recent.0.name", "Evening").
		AssertProp("recent.0.sport", "running").
		AssertPropCount("recent.0.route", 3).
		AssertProp("recent.1.name", "Morning Loop").
		AssertProp("recent.1.id", sha(fit)).
		AssertProp("recent.1.start_time", "2024-01-02T07:04:05Z").
		AssertProp("recent.1.distance_m", 500).
		AssertProp("recent.1.timer_seconds", 59).
		AssertProp("recent.1.elapsed_seconds", 60).
		AssertProp("recent.1.max_heart_rate", 159).
		AssertPropCount("recent.1.route", 60).
		AssertPropCount("recent.1.heart_rate", 120).
		AssertPropCount("recent.1.speed", 120).
		AssertProp("empty", false)
}

func TestActivitiesTakeTheirNamesFromTheStravaArchive(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	importArchive(client, &user, "strava", "export.zip", stravaArchive(t)).AssertRedirect("/imports")

	// The manual activity has no file, so it isn't one of them.
	client.ActingAs(&user).Get("/").AssertOK().
		AssertPropCount("recent", 2).
		AssertProp("recent.0.name", "Evening Run").
		AssertProp("recent.1.name", "Morning Run")
}

// storeActivityFile puts an activity_file record straight into the raw store,
// without its file.
func storeActivityFile(t *testing.T, client *laraveltest.Client, userID int64, id string, distance float64, deleted bool) {
	t.Helper()
	storeActivityFileFrom(t, client, userID, "strava", "Track_"+id[:4]+".fit", id, distance, deleted)
}

func storeWorkout(t *testing.T, client *laraveltest.Client, userID int64, id string, start time.Time) {
	t.Helper()
	at := start.Format(time.RFC3339)
	storeRowsFrom(t, client, userID, "strava", rawRow{kind: "activity_file", id: id, at: at, payload: map[string]any{
		"file":    map[string]any{"sha256": id, "name": "Track_" + id[:4] + ".fit", "format": "fit"},
		"summary": map[string]any{"sport": "running", "start_time": at, "distance_m": 1000, "elapsed_seconds": 1800},
	}})
}

func storeActivityFileFrom(t *testing.T, client *laraveltest.Client, userID int64, source, name, id string, distance float64, deleted bool) {
	t.Helper()
	start := time.Date(2024, 3, 1, 6, 0, 0, 0, time.UTC)
	payload, err := json.Marshal(map[string]any{
		"file": map[string]any{"sha256": id, "name": name, "format": "fit"},
		"summary": map[string]any{
			"sport": "running", "start_time": start.Format(time.RFC3339), "distance_m": distance, "elapsed_seconds": 1800,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	input := actions.RawInput{Kind: "activity_file", ExternalID: id, RecordedAt: &start, Payload: payload, Deleted: deleted}
	if _, err := actions.StoreRawRecords(client.Context(), userID, source, []actions.RawInput{input}); err != nil {
		t.Fatal(err)
	}
}

func TestHomeShowsEachActivitysLatestRevisionAndLeavesOutDeletedOnes(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	kept, gone := strings.Repeat("a", 64), strings.Repeat("b", 64)

	storeActivityFile(t, client, user.ID, kept, 1000, false)
	storeActivityFile(t, client, user.ID, kept, 2000, false)
	storeActivityFile(t, client, user.ID, gone, 3000, false)
	storeActivityFile(t, client, user.ID, gone, 0, true)

	// Without its original file an activity has no route or series.
	client.ActingAs(&user).Get("/").AssertOK().
		AssertPropCount("recent", 1).
		AssertProp("recent.0.id", kept).
		AssertProp("recent.0.name", "Track aaaa").
		AssertProp("recent.0.distance_m", 2000).
		AssertPropCount("recent.0.route", 0)
}

func TestPeopleSeeOnlyTheirOwnRecordsOnHome(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	storeActivityFile(t, client, owner.ID, strings.Repeat("c", 64), 1000, false)

	client.ActingAs(&other).Get("/").AssertOK().AssertProp("empty", true).AssertPropCount("recent", 0)
	client.ActingAs(&other).Get("/").AssertOK().
		AssertProp("highlights.sleep", nil).AssertPropCount("highlights.metrics", 0)
}

func TestAnActivitysTrackIsDrawnOnceAndKept(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	fit := fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true, timestampOnly: true})
	sum := sha(fit)
	importFiles(client, &user, "strava", entry{"Run.fit", string(fit)}).AssertRedirect("/imports")

	client.ActingAs(&user).Get("/").AssertOK().AssertPropCount("recent.0.route", 60)
	cached := fmt.Sprintf("derived/tracks/v1/%d/%s/%s.json", user.ID, sum[:2], sum)
	client.Disk("local").AssertExists(cached)

	// Drawn again, the track would be empty without its original.
	if err := storage.Delete(client.Context(), fmt.Sprintf("raw-files/%d/%s/%s", user.ID, sum[:2], sum)); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).Get("/").AssertOK().
		AssertPropCount("recent.0.route", 60).
		AssertPropCount("recent.0.heart_rate", 120)
}

func TestActivitiesComeFromEverySource(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	strava, fit := strings.Repeat("d", 64), strings.Repeat("e", 64)
	storeActivityFile(t, client, user.ID, strava, 1000, false)
	storeActivityFileFrom(t, client, user.ID, "google-takeout",
		"2024-03-01T06_00_00.000+00_00_PT30M_Trail_Running.tcx", fit, 2000, false)
	storeActivityFile(t, client, user.ID, strava, 0, true)

	client.ActingAs(&user).Get("/").AssertOK().
		AssertPropCount("recent", 1).
		AssertProp("recent.0.name", "Trail Running")
}

func TestHomeShowsAnActivityOfSeveralSourcesOnce(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	file := strings.Repeat("d", 64)
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneExercise("run", "com.example.band", "running", "2024-03-01T06:00:20Z", "2024-03-01T06:30:00Z"))
	storeActivityFile(t, client, user.ID, file, 1000, false)

	client.ActingAs(&user).Get("/").AssertOK().
		AssertPropCount("recent", 1).
		AssertProp("recent.0.id", file)
}

// earlyTrack is the activity file of a walk from 06:00 to 06:30, at 2 m/s. Its
// track has five faster hours before it and ten minutes after, and holds a
// heart rate during the walk only when given one.
func earlyTrack(heartRate int) string {
	var track strings.Builder
	walk, dist := time.Date(2024, 3, 9, 6, 0, 0, 0, time.UTC), 0
	for minute := -300; minute <= 40; minute++ {
		bpm, metres := 100, 600
		if minute > 0 && minute <= 30 {
			metres = 120
		}
		if minute >= 0 && minute <= 30 {
			bpm = heartRate
		}
		dist += metres
		fmt.Fprintf(&track, "<Trackpoint><Time>%s</Time><Position><LatitudeDegrees>%f</LatitudeDegrees><LongitudeDegrees>10</LongitudeDegrees></Position><DistanceMeters>%d</DistanceMeters>",
			walk.Add(time.Duration(minute)*time.Minute).Format(time.RFC3339), 50+float64(dist)/111_000, dist)
		if bpm > 0 {
			fmt.Fprintf(&track, "<HeartRateBpm><Value>%d</Value></HeartRateBpm>", bpm)
		}
		track.WriteString("</Trackpoint>")
	}
	return `<TrainingCenterDatabase><Activities><Activity Sport="Walking"><Lap><TotalTimeSeconds>1500</TotalTimeSeconds><DistanceMeters>3600</DistanceMeters><Track>` +
		track.String() + `</Track></Lap></Activity></Activities></TrainingCenterDatabase>`
}

func importEarlyTrack(t *testing.T, client *laraveltest.Client, user *models.User, start, file string) {
	t.Helper()
	importArchive(client, user, "google-takeout", "takeout.zip", zipOf(t,
		entry{"Takeout/Fit/Activities/2024-03-09T" + start + ".000+00_00_PT25M_Walking.tcx", file})).AssertRedirect("/imports")
}

func latestTrack(t *testing.T, client *laraveltest.Client, userID int64) *archives.Track {
	t.Helper()
	recent, err := activities.Recent(client.Context(), userID, 1)
	if err != nil || len(recent) != 1 {
		t.Fatalf("recent = %+v, %v", recent, err)
	}
	track, err := activities.Track(client.Context(), userID, recent[0])
	if err != nil {
		t.Fatal(err)
	}
	return track
}

func TestAFitFilesSeriesAreOfItsSessionsTime(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	importEarlyTrack(t, client, &user, "06_00_00", earlyTrack(150))

	whole := latestTrack(t, client, user.ID)
	if len(whole.Route) != 200 || len(whole.HeartRate) != 120 || whole.HeartRate[0] != 100 || whole.Speed[0] != 10 {
		t.Fatalf("without a session = %+v", whole)
	}

	// The track drawn before is of other times.
	session := fitSession("walk", "walking", "2024-03-09T06:00:00Z", "2024-03-09T06:30:00Z", nil)
	storeRows(t, client, user.ID, session)
	for range 2 {
		got := latestTrack(t, client, user.ID)
		if !reflect.DeepEqual(got.HeartRate, slices.Repeat([]float64{150}, 120)) || !reflect.DeepEqual(got.Speed, slices.Repeat([]float64{2}, 120)) || !reflect.DeepEqual(got.Route, whole.Route) {
			t.Fatalf("with its session = %+v", got)
		}
	}

	longer := fitSession("walk", "walking", "2024-03-09T06:00:00Z", "2024-03-09T06:40:00Z", nil)
	storeRows(t, client, user.ID, longer)
	if got := latestTrack(t, client, user.ID); got.HeartRate[0] != 150 || got.HeartRate[119] != 100 || got.Speed[119] != 10 {
		t.Fatalf("with a longer session = %+v", got)
	}

	longer.deleted = true
	storeRows(t, client, user.ID, longer)
	if got := latestTrack(t, client, user.ID); !reflect.DeepEqual(got, whole) {
		t.Fatalf("without its session again = %+v", got)
	}
}

func TestAFitFileWithoutSamplesInItsSessionShowsTheDevicesHeartRate(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	importEarlyTrack(t, client, &user, "06_00_00", earlyTrack(0))
	storeRows(t, client, user.ID,
		fitSession("walk", "walking", "2024-03-09T06:00:00Z", "2024-03-09T06:30:00Z", nil),
		rawRow{kind: "health.heart_rate", at: "2024-03-09T06:10:00Z", payload: map[string]any{"beats per minute": "133", "data source": "Band"}})

	client.ActingAs(&user).Get("/").AssertOK().
		AssertPropCount("recent", 1).
		AssertPropCount("recent.0.heart_rate", 30).
		AssertProp("recent.0.heart_rate.0", 133).
		AssertProp("recent.0.speed.0", 2)
}

func TestAFitFileWhoseTrackEndsBeforeItsSessionHasNoSeries(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	importEarlyTrack(t, client, &user, "07_00_00", earlyTrack(150))
	storeRows(t, client, user.ID, fitSession("walk", "walking", "2024-03-09T07:00:00Z", "2024-03-09T07:30:00Z", nil))

	if got := latestTrack(t, client, user.ID); got.HeartRate != nil || got.Speed != nil || len(got.Route) != 200 {
		t.Fatalf("got %+v", got)
	}
}

func TestAnOrdinaryFilesSeriesAreOfItsTrack(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	// A reading each second for 59 seconds, of an activity of 60.
	importFiles(client, &user, "strava", entry{"Run.fit", string(fitActivity(t, fitOptions{sport: typedef.SportRunning, heartRate: true}))}).AssertRedirect("/imports")

	heartRate := make([]float64, 120)
	for second := range 60 {
		for slice := min(119, second*120/59); slice < 120; slice++ {
			heartRate[slice] = float64(140 + second%20)
		}
	}
	got := latestTrack(t, client, user.ID)
	if !reflect.DeepEqual(got.HeartRate, heartRate) || !reflect.DeepEqual(got.Speed, slices.Repeat([]float64{8.47}, 120)) {
		t.Fatalf("got %+v", got)
	}
}

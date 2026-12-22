package feature_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/muktihari/fit/profile/typedef"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestHomeWithoutRecordsIsEmpty(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("Home").
		AssertProp("empty", true).AssertPropCount("recent", 0).
		AssertProp("highlights.sleep", nil).AssertPropCount("highlights.metrics", 0)
	client.ActingAs(&user).Get("/records").AssertOK().AssertInertia("Kinds").AssertPropCount("imports", 0).
		AssertDeferred("inventory").LoadDeferredProps().AssertPropCount("inventory", 0)
	client.ActingAs(&user).Get("/days").AssertOK().AssertInertia("Day").AssertPropCount("day.kinds", 0)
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
	client.ActingAs(&user).Get("/records").AssertOK().
		AssertProp("imports.0.kind", "strava").
		AssertProp("imports.0.status", "done").
		LoadDeferredProps().
		AssertProp("inventory.0.source", "strava").
		AssertProp("inventory.0.kind", "activity_file").
		AssertProp("inventory.0.records", 2).
		AssertProp("inventory.0.revisions", 2)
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
	client.ActingAs(&user).Get("/records").LoadDeferredProps().
		AssertProp("inventory.0.records", 1).
		AssertProp("inventory.0.deleted", 1).
		AssertProp("inventory.0.revisions", 4)
}

func TestPeopleSeeOnlyTheirOwnRecordsOnHome(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	storeActivityFile(t, client, owner.ID, strings.Repeat("c", 64), 1000, false)

	client.ActingAs(&other).Get("/").AssertOK().AssertProp("empty", true).AssertPropCount("recent", 0)
	client.ActingAs(&other).Get("/days").AssertOK().AssertPropCount("day.kinds", 0).AssertPropCount("month.presence", 0)
	client.ActingAs(&other).Get("/records").AssertOK().LoadDeferredProps().AssertPropCount("inventory", 0)
	client.ActingAs(&other).Get("/records?source=strava&kind=activity_file").AssertOK().AssertPropCount("rows.data", 0)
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

func TestActivitiesComeFromEverySourceAndShowOnTheirDay(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	strava, fit := strings.Repeat("d", 64), strings.Repeat("e", 64)
	storeActivityFile(t, client, user.ID, strava, 1000, false)
	storeActivityFileFrom(t, client, user.ID, "google-takeout",
		"2024-03-01T06_00_00.000+00_00_PT30M_Trail_Running.tcx", fit, 2000, false)

	// Both started 2024-03-01 06:00 UTC and ran half an hour.
	client.ActingAs(&user).Get("/").AssertOK().AssertPropCount("recent", 2)
	client.ActingAs(&user).Get("/days").AssertOK().
		AssertProp("day.date", "2024-03-01").
		AssertPropCount("day.activities", 2).
		AssertProp("day.activities.0.name", "Track dddd").
		AssertProp("day.activities.1.name", "Trail Running").
		AssertPropCount("day.spans", 2).
		AssertProp("day.spans.0.source", "google-takeout").
		AssertProp("day.spans.0.kind", "activity_file").
		AssertProp("day.spans.0.spans.0.start", 21600).
		AssertProp("day.spans.0.spans.0.end", 23400).
		AssertProp("day.spans.0.spans.0.label", "running")

	client.ActingAs(&user).Get("/days?day=2024-03-02").AssertOK().
		AssertPropCount("day.activities", 0).AssertPropCount("day.spans", 0).
		AssertProp("day.earlier", "2024-03-01").AssertProp("day.later", nil)
}

package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/database/factories"
	"app/database/migrations"
	"app/jobs"
	"app/models"
	"app/tests"
)

func queuedJobs(t *testing.T, client *laraveltest.Client) int {
	t.Helper()
	n, err := db.Table("jobs").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnImportLeftWithoutAJobIsQueuedAgain(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(), laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	user := client.Create(factories.User)
	lost := importIn(t, client, user.ID, "strava", models.ImportQueued)
	importIn(t, client, user.ID, "strava", models.ImportRunning)
	importIn(t, client, user.ID, "strava", models.ImportDone)
	queued := importIn(t, client, user.ID, "strava", models.ImportQueued)
	if _, err := queue.Dispatch(client.Context(), jobs.RunImport{ImportID: queued.ID}); err != nil {
		t.Fatal(err)
	}
	// Another job with the same ID in it isn't the import's.
	if _, err := queue.Dispatch(client.Context(), jobs.SyncConnection{ConnectionID: lost.ID}); err != nil {
		t.Fatal(err)
	}

	requeue := func() {
		t.Helper()
		if err := jobs.QueueLostImports(client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	requeue()
	if n := queuedJobs(t, client); n != 2 {
		t.Fatalf("%d jobs, want 2: an import just uploaded may be about to get its job", n)
	}

	client.Travel(2 * time.Minute)
	requeue()
	requeue()
	if n := queuedJobs(t, client); n != 3 {
		t.Errorf("%d jobs, want 3: one more, for the import without one", n)
	}
	last, err := db.SelectOne[int64](client.Context(), "select (payload::json->'data'->>'ImportID')::bigint from jobs order by id desc limit 1")
	if err != nil {
		t.Fatal(err)
	}
	if last != lost.ID {
		t.Errorf("queued import %d, want %d", last, lost.ID)
	}
}

func TestAnUploadRecordedTwiceBecomesOneImport(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	ctx := client.Context()
	user := client.Create(factories.User)
	if _, err := db.Exec(ctx, "alter table imports drop constraint imports_path_unique"); err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, path := range []string{"imports/a", "imports/b", "imports/b", "imports/c"} {
		imp := models.Import{UserID: user.ID, Kind: "strava", Name: "a.zip", Path: path, Status: models.ImportQueued}
		if err := model.Create(ctx, &imp); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, imp.ID)
	}

	for _, migration := range migrations.All {
		if migration.Name == "2027_01_01_000000_make_import_paths_unique" {
			if err := migration.Run(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}

	client.AssertDatabaseMissing("imports", db.Values{"id": ids[1]})
	client.AssertDatabaseCount("imports", 3)
}
